// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sort"
	"strconv"
	"time"
)

// srcSLA is each container, environment and plugin subject (a pod, VM, system container)
// against the uptime and availability target set for it, over the report's own period.
const srcSLA = "int_sla"

// slaPageSize is the host route's largest page.
const slaPageSize = 500

// slaMaxWindow is the longest period the host answers for in one read.
const slaMaxWindow = 366 * 24 * time.Hour

// slaFigure is one promised percentage. Met is nil when nothing was observed to judge.
type slaFigure struct {
	Target         *float64 `json:"target"`
	Percent        *float64 `json:"percent"`
	AllowedSeconds int64    `json:"allowedSeconds"`
	UsedSeconds    int64    `json:"usedSeconds"`
	Met            *bool    `json:"met"`
}

type slaRow struct {
	Environment  string    `json:"-"`
	SubjectType  string    `json:"subjectType"`
	SubjectID    string    `json:"subjectId"`
	SubjectName  string    `json:"subjectName"`
	Status       string    `json:"status"`
	Source       string    `json:"source"`
	Uptime       slaFigure `json:"uptime"`
	Availability slaFigure `json:"availability"`
}

func (r slaRow) name() string {
	if r.SubjectName != "" {
		return r.SubjectName
	}
	return r.SubjectID
}

func (r slaRow) hasTarget() bool { return r.Uptime.Target != nil || r.Availability.Target != nil }

func (f slaFigure) broken() bool { return f.Met != nil && !*f.Met }

// collectSLA reads the report's environment, or every environment when the report spans them
// all, for the exact period on its cover rather than the 30 days the interface shows.
func collectSLA(ctx context.Context, api *hostAPI, d *integrationsData, period Period) {
	started := time.Now()
	const label = "SLA targets"
	type env struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	envs, note := []env{{ID: api.envID}}, ""
	if api.envID == "" {
		ok, failed := api.doGet(ctx, "/api/environments", nil, &envs)
		if !ok {
			api.record(srcSLA, label, false, failed, started)
			return
		}
		if len(envs) > availabilityEnvCap {
			note = strconv.Itoa(len(envs)-availabilityEnvCap) + " environments beyond the first " + strconv.Itoa(availabilityEnvCap) + " were not read"
			envs = envs[:availabilityEnvCap]
		}
	}
	params := map[string]string{"per_page": strconv.Itoa(slaPageSize)}
	if !period.Start.IsZero() && period.End.After(period.Start) {
		from := period.Start
		if period.End.Sub(from) > slaMaxWindow {
			from = period.End.Add(-slaMaxWindow)
			note = joinNotes(note, "only the last 366 days of the period are measured")
		}
		params["from"], params["to"] = from.UTC().Format(time.RFC3339), period.End.UTC().Format(time.RFC3339)
	}
	per := make([][]slaRow, len(envs))
	notes := make([]string, len(envs))
	short := make([]bool, len(envs))
	fanOut(len(envs), func(i int) {
		name := envs[i].Name
		if name == "" {
			name = envs[i].ID
		}
		for page := 1; len(per[i]) < availabilitySubjectCap; page++ {
			q := map[string]string{"env": envs[i].ID, "page": strconv.Itoa(page)}
			for k, v := range params {
				q[k] = v
			}
			var p struct {
				Items []slaRow `json:"items"`
				Total int      `json:"total"`
			}
			ok, failed := api.doGet(ctx, "/api/availability/sla", q, &p)
			if !ok {
				if page == 1 {
					notes[i] = failed
				}
				short[i] = page > 1
				return
			}
			for _, r := range p.Items {
				r.Environment = name
				per[i] = append(per[i], r)
			}
			if len(p.Items) == 0 || len(per[i]) >= p.Total {
				return
			}
		}
		short[i] = true
	})
	d.SLA = nil
	for i := range per {
		d.SLA = append(d.SLA, per[i]...)
		if short[i] {
			note = joinNotes(note, "not every subject of "+envs[i].Name+" was read")
		}
	}
	denied, missing := countNotes(notes)
	ok, outcome := itemOutcome(len(envs), denied, missing)
	api.record(srcSLA, label, ok, joinNotes(outcome, note), started)
}

func slaMinutes(seconds int64) float64 { return float64(seconds) / 60 }

func projectSLA(d *integrationsData, add func(map[string]any) bool) {
	for _, r := range d.SLA {
		if !add(map[string]any{
			"environment": r.Environment, "subject_type": r.SubjectType, "subject": r.name(), "target_source": r.Source,
			"uptime_percent": r.Uptime.Percent, "uptime_target": r.Uptime.Target, "uptime_met": r.Uptime.Met,
			"uptime_used_minutes": slaMinutes(r.Uptime.UsedSeconds), "uptime_allowed_minutes": slaMinutes(r.Uptime.AllowedSeconds),
			"availability_percent": r.Availability.Percent, "availability_target": r.Availability.Target, "availability_met": r.Availability.Met,
			"availability_used_minutes": slaMinutes(r.Availability.UsedSeconds), "availability_allowed_minutes": slaMinutes(r.Availability.AllowedSeconds),
		}) {
			return
		}
	}
}

func slaSourceCatalog() sourceDescriptor {
	return sourceDescriptor{srcSLA, "SLA targets: per container, environment, pod, virtual machine or system container, the uptime target (running, even if degraded) and the availability target (running and healthy), the measured percentages over the period, whether each was met, and the minutes used of the minutes the target allows",
		[]string{"environment", "subject_type", "subject", "target_source", "uptime_percent", "uptime_target", "uptime_met", "uptime_used_minutes", "uptime_allowed_minutes",
			"availability_percent", "availability_target", "availability_met", "availability_used_minutes", "availability_allowed_minutes"}}
}

// slaTableCap bounds the printed rows; the summary above the table always counts them all.
const slaTableCap = 60

func slaCells(f slaFigure) (measured, target, left Cell) {
	if f.Target == nil {
		return cell("—"), cell("—"), cell("—")
	}
	target = cell(strconv.FormatFloat(*f.Target, 'f', -1, 64) + "%")
	if f.Percent == nil || f.Met == nil {
		return cell("not observed"), target, cell("—")
	}
	gap := slaMinutes(f.AllowedSeconds - f.UsedSeconds)
	if !*f.Met {
		return cellStatus(fmtUptime(*f.Percent), StatusBad), target, cellStatus(fmtDuration(-gap)+" over", StatusBad)
	}
	tone, text := StatusGood, "none"
	if gap > 0 {
		text = fmtDuration(gap)
	}
	if f.AllowedSeconds > 0 && float64(f.UsedSeconds) >= 0.75*float64(f.AllowedSeconds) {
		tone = StatusWarn
	}
	return cellStatus(fmtUptime(*f.Percent), tone), target, cellStatus(text, tone)
}

// buildSLASection is the reports' account of every promise made: how many held, and each
// subject with a target, broken ones first. Without the source it prints nothing.
func buildSLASection(b *buildCtx) []Section {
	if !b.snap.available(srcSLA) {
		return nil
	}
	sec := section(Tactical, "SLA targets")
	var rows []slaRow
	broken, unseen := 0, 0
	for _, r := range b.snap.Integrations.SLA {
		if !r.hasTarget() {
			continue
		}
		rows = append(rows, r)
		switch {
		case r.Uptime.broken() || r.Availability.broken():
			broken++
		case r.Uptime.Met == nil && r.Availability.Met == nil:
			unseen++
		}
	}
	if len(rows) == 0 {
		sec.Blocks = append(sec.Blocks, para("No SLA target is set for anything in this report. Targets are set in McHarbor under SLA targets, per workload or as a default for its type."))
		return []Section{sec}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return (rows[i].Uptime.broken() || rows[i].Availability.broken()) && !rows[j].Uptime.broken() && !rows[j].Availability.broken()
	})
	cells := [][]Cell{}
	for _, r := range rows {
		if len(cells) == slaTableCap {
			break
		}
		um, ut, ul := slaCells(r.Uptime)
		am, at, al := slaCells(r.Availability)
		cells = append(cells, []Cell{cell(r.name()), cell(r.SubjectType), cell(r.Environment), um, ut, ul, am, at, al})
	}
	note := "Left is the disruption a target still allows over this period."
	if len(rows) > slaTableCap {
		note = "Showing " + fmtInt(slaTableCap) + " of " + fmtInt(len(rows)) + " with a target, broken ones first. " + note
	}
	kept := len(rows) - broken - unseen
	summary := []KPI{{Label: "With a target", Value: fmtInt(len(rows))},
		{Label: "Kept", Value: fmtInt(kept), Target: fmtInt(len(rows)), Status: countStatus(broken, 0, 2)},
		{Label: "Broken", Value: fmtInt(broken), Target: "0", Status: countStatus(broken, 0, 2)}}
	if unseen > 0 {
		summary = append(summary, KPI{Label: "Not observed", Value: fmtInt(unseen), Status: StatusMuted})
	}
	sec.Blocks = append(sec.Blocks,
		para("Uptime is the share of observed time a workload was running, even if degraded. Availability counts only the time it was running and healthy. Time McHarbor could not observe is never held against a target."),
		kpis(summary...),
		table([]Column{{Label: "Workload", Width: 2.2}, {Label: "Type", Width: 1.1}, {Label: "Environment", Width: 1.3},
			{Label: "Uptime", Width: 1, Align: "right"}, {Label: "Target", Width: 0.9, Align: "right"}, {Label: "Left", Width: 1.2, Align: "right"},
			{Label: "Availability", Width: 1.1, Align: "right"}, {Label: "Target", Width: 0.9, Align: "right"}, {Label: "Left", Width: 1.2, Align: "right"}},
			cells, "Workloads against their SLA targets", note))
	return []Section{sec}
}
