// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// reportVMBalanceHistory is the report type for what balancing moved and what it did to the
// imbalance score. The facets answer how uneven the hosts are now; this answers what changed.
const reportVMBalanceHistory = "kvm-balance-history"

// balanceMovesBetween lists the moves recorded in [from, to], oldest first. The window is
// compared as RFC 3339 text, which orders the same as time for the UTC stamps stored here.
func (s *Service) balanceMovesBetween(ctx context.Context, from, to time.Time) ([]BalanceMove, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, group_id, vm_id, vm_name, from_env, to_env, triggered_by, reason, status,
		       COALESCE(error, ''), score_before, score_after, created_at, updated_at
		  FROM plugin_addon_kvm_balance_moves
		 WHERE created_at >= ? AND created_at <= ? ORDER BY created_at LIMIT ?`,
		from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339), maxRows)
	if err != nil {
		return nil, fmt.Errorf("reading balancing moves for the report: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []BalanceMove{}
	for rows.Next() {
		var m BalanceMove
		var created, updated string
		if err := rows.Scan(&m.ID, &m.GroupID, &m.VMID, &m.VMName, &m.From, &m.To, &m.Trigger, &m.Reason,
			&m.Status, &m.Error, &m.ScoreBefore, &m.ScoreAfter, &created, &updated); err != nil {
			return nil, fmt.Errorf("reading a balancing move for the report: %w", err)
		}
		m.CreatedAt, m.UpdatedAt = parseTime(created), parseTime(updated)
		out = append(out, m)
	}
	return out, rows.Err()
}

// balanceGroupHistory is one group's moves in the period, with the score its first move started
// from and the score its last completed move predicted.
type balanceGroupHistory struct {
	name      string
	moves     int
	completed int
	failed    int
	before    float64
	after     float64
	hasAfter  bool
}

// balanceHistory is the period's moves reduced to what the report shows.
type balanceHistory struct {
	moves     []BalanceMove
	groups    []*balanceGroupHistory
	completed int
	failed    int
	byTrigger map[string]int
	byWeek    map[string]int
	failures  []BalanceMove
}

// assessBalanceHistory folds moves (oldest first) into per-group figures. A move still running
// counts as neither completed nor failed, and a group with no completed move reports no "after".
func assessBalanceHistory(moves []BalanceMove, names map[string]string) balanceHistory {
	h := balanceHistory{moves: moves, byTrigger: map[string]int{}, byWeek: map[string]int{}}
	index := map[string]*balanceGroupHistory{}
	for _, m := range moves {
		g, ok := index[m.GroupID]
		if !ok {
			name := names[m.GroupID]
			if name == "" {
				name = "—"
			}
			g = &balanceGroupHistory{name: name, before: m.ScoreBefore}
			index[m.GroupID] = g
			h.groups = append(h.groups, g)
		}
		g.moves++
		h.byTrigger[m.Trigger]++
		year, week := m.CreatedAt.ISOWeek()
		h.byWeek[fmt.Sprintf("%d-W%02d", year, week)]++
		switch m.Status {
		case balMoveCompleted:
			g.completed++
			h.completed++
			g.after, g.hasAfter = m.ScoreAfter, true
		case balMoveFailed:
			g.failed++
			h.failed++
			h.failures = append(h.failures, m)
		}
	}
	sort.SliceStable(h.groups, func(i, j int) bool { return h.groups[i].moves > h.groups[j].moves })
	return h
}

func scoreText(v float64) string { return fmt.Sprintf("%.1f", v) }

func balanceHistorySections(h balanceHistory, envName func(string) string) []plugin.ReportSection {
	lead := "No balancing moves were recorded in this period."
	if len(h.moves) > 0 {
		lead = fmt.Sprintf("Balancing recorded %s in this period across %s; %d completed and %d failed.",
			plural(len(h.moves), "move", "moves"), plural(len(h.groups), "group", "groups"), h.completed, h.failed)
	}
	summary := []plugin.ReportBlock{
		leadBlock(lead),
		{Kind: "kpis", KPIs: []plugin.ReportKPI{
			{Label: "Moves", Value: fmt.Sprintf("%d", len(h.moves))},
			{Label: "Completed", Value: fmt.Sprintf("%d", h.completed)},
			{Label: "Failed", Value: fmt.Sprintf("%d", h.failed), Status: kpiStatus(h.failed == 0)},
			{Label: "Groups", Value: fmt.Sprintf("%d", len(h.groups))},
		}},
	}
	if len(h.byWeek) > 0 {
		weeks := make([]string, 0, len(h.byWeek))
		for w := range h.byWeek {
			weeks = append(weeks, w)
		}
		sort.Strings(weeks)
		points := make([]plugin.ReportChartPoint, 0, len(weeks))
		for _, w := range weeks {
			points = append(points, chartPoint(w, float64(h.byWeek[w]), ""))
		}
		summary = append(summary, barChart("Moves per week", "moves", points))
	}
	if len(h.byTrigger) > 0 {
		triggers := make([]string, 0, len(h.byTrigger))
		for t := range h.byTrigger {
			triggers = append(triggers, t)
		}
		sort.Strings(triggers)
		points := make([]plugin.ReportChartPoint, 0, len(triggers))
		for _, t := range triggers {
			points = append(points, chartPoint(t, float64(h.byTrigger[t]), ""))
		}
		summary = append(summary, donutChart("Moves by trigger", points))
	}
	sections := []plugin.ReportSection{{Level: "summary", Title: "Summary", Blocks: summary}}

	rows := make([][]plugin.ReportCell, 0, len(h.groups))
	for _, g := range h.groups {
		after := plugin.ReportCell{Text: "—"}
		if g.hasAfter {
			after = plugin.ReportCell{Text: scoreText(g.after)}
			if g.after <= g.before {
				after.Status = "success"
			}
		}
		rows = append(rows, []plugin.ReportCell{
			{Text: g.name}, {Text: fmt.Sprintf("%d", g.moves)}, {Text: fmt.Sprintf("%d", g.completed)},
			countCell(g.failed, "danger"), {Text: scoreText(g.before)}, after,
		})
	}
	sections = append(sections, plugin.ReportSection{Level: "tactical", Title: "Groups", Blocks: []plugin.ReportBlock{{
		Kind: "table",
		Columns: []plugin.ReportColumn{
			{Label: "Group"}, {Label: "Moves", Align: "right"}, {Label: "Completed", Align: "right"},
			{Label: "Failed", Align: "right"}, {Label: "Score before", Align: "right"}, {Label: "Score after", Align: "right"},
		},
		Rows:    rows,
		Caption: "Score before is the imbalance when the group's first move in the period was planned; score after is what its last completed move predicted. Lower is more even.",
	}}})

	if len(h.failures) > 0 {
		failed := make([][]plugin.ReportCell, 0, len(h.failures))
		for i := len(h.failures) - 1; i >= 0; i-- {
			m := h.failures[i]
			failed = append(failed, []plugin.ReportCell{
				{Text: m.CreatedAt.Format("2006-01-02 15:04")}, {Text: m.VMName},
				{Text: envName(m.From) + " → " + envName(m.To)}, {Text: m.Error},
			})
		}
		sections = append(sections, plugin.ReportSection{Level: "operational", Title: "Failed moves", Blocks: []plugin.ReportBlock{{
			Kind:    "table",
			Columns: []plugin.ReportColumn{{Label: "Started"}, {Label: "Guest"}, {Label: "Move"}, {Label: "Error"}},
			Rows:    failed,
		}}})
	}
	return sections
}

// buildBalanceHistory reads the period's moves and composes the balancing history report.
func (r *reportProvider) buildBalanceHistory(
	ctx context.Context,
	req plugin.ReportRequest,
	sources []plugin.ReportSourceStatus,
	notes []string,
) (plugin.ReportResult, error) {
	svc := r.plugin.svc
	from, to := reportWindow(req, time.Now().UTC())
	started := time.Now()
	moves, err := svc.balanceMovesBetween(ctx, from, to)
	if err != nil {
		return plugin.ReportResult{}, err
	}
	if env := req.EnvironmentID; env != "" {
		kept := moves[:0]
		for _, m := range moves {
			if m.From == env || m.To == env {
				kept = append(kept, m)
			}
		}
		moves = kept
	}
	groups, err := svc.ListBalanceGroups(ctx)
	if err != nil {
		return plugin.ReportResult{}, err
	}
	names := make(map[string]string, len(groups))
	for _, g := range groups {
		names[g.ID] = g.Name
	}
	sources = append(sources, plugin.ReportSourceStatus{
		Key: "kvm_balance_moves", Label: "Balancing move history", OK: true, DurationMS: time.Since(started).Milliseconds(),
	})
	if len(moves) >= maxRows {
		notes = append(notes, fmt.Sprintf("The period holds more than %d moves; the earliest are shown.", maxRows))
	}
	h := assessBalanceHistory(moves, names)
	return plugin.ReportResult{Sections: balanceHistorySections(h, func(id string) string { return svc.envName(ctx, id) }), Sources: sources, Notes: notes}, nil
}
