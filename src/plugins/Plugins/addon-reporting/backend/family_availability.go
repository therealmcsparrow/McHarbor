// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sort"
	"strconv"
	"time"
)

// srcAvailability is the host's availability history: per subject (container, environment
// or a plugin's subject such as a pod), its current state and the share of time it was up
// over the last day, week and month, read from /api/availability/subjects.
const srcAvailability = "int_availability"

// availabilityEnvCap bounds how many environments an all-environment report reads.
const availabilityEnvCap = 50

type availabilityRow struct {
	Environment string
	SubjectType string
	Subject     string
	Group       string
	Status      string
	Since       string
	Uptime24h   *float64
	Uptime7d    *float64
	Uptime30d   *float64
}

type availabilitySubject struct {
	SubjectType   string   `json:"subjectType"`
	SubjectName   string   `json:"subjectName"`
	SubjectID     string   `json:"subjectId"`
	GroupKey      string   `json:"groupKey"`
	Status        string   `json:"status"`
	Since         string   `json:"since"`
	Uptime24h     *float64 `json:"uptime24h"`
	Uptime7d      *float64 `json:"uptime7d"`
	Uptime30d     *float64 `json:"uptime30d"`
	EnvironmentID string   `json:"environmentId"`
}

// collectAvailability reads the subjects list for the report's environment, or for every
// environment when the report spans them all, since the host route answers per environment.
func collectAvailability(ctx context.Context, api *hostAPI, d *integrationsData) {
	started := time.Now()
	const label = "Availability history"
	type env struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	envs := []env{{ID: api.envID}}
	envsLeft := 0
	if api.envID == "" {
		if ok, note := api.doGet(ctx, "/api/environments", nil, &envs); !ok {
			api.record(srcAvailability, label, false, note, started)
			return
		}
		if len(envs) > availabilityEnvCap {
			envsLeft = len(envs) - availabilityEnvCap
			envs = envs[:availabilityEnvCap]
		}
	}
	per := make([][]availabilityRow, len(envs))
	notes := make([]string, len(envs))
	results := make([]pagesResult, len(envs))
	fanOut(len(envs), func(i int) {
		res := availabilityPages(ctx, api, envs[i].ID)
		if res.note != "" {
			notes[i] = res.note
			return
		}
		results[i] = res
		subjects := res.subjects
		name := envs[i].Name
		if name == "" {
			name = envs[i].ID
		}
		for _, s := range subjects {
			subject := s.SubjectName
			if subject == "" {
				subject = s.SubjectID
			}
			per[i] = append(per[i], availabilityRow{
				Environment: name, SubjectType: s.SubjectType, Subject: subject, Group: s.GroupKey,
				Status: s.Status, Since: s.Since, Uptime24h: s.Uptime24h, Uptime7d: s.Uptime7d, Uptime30d: s.Uptime30d,
			})
		}
	})
	d.Availability, d.AvailabilityOmitted, d.AvailabilityPageFailed, d.AvailabilityEnvsOmitted = nil, 0, 0, envsLeft
	for i, rows := range per {
		d.Availability = append(d.Availability, rows...)
		if results[i].pageFailed {
			d.AvailabilityPageFailed++
		} else {
			d.AvailabilityOmitted += results[i].omitted
		}
	}
	denied, missing := countNotes(notes)
	ok, note := itemOutcome(len(envs), denied, missing)
	if ok {
		note = joinNotes(note, availabilityShortfall(d))
	}
	api.record(srcAvailability, label, ok, note, started)
}

// availabilityShortfall says, in one line, what the source did not read and why: subjects
// past the per-environment cap, environments whose listing failed part way, and
// environments past the environment cap. Empty when it read everything.
func availabilityShortfall(d *integrationsData) string {
	var parts []string
	if d.AvailabilityOmitted > 0 {
		parts = append(parts, strconv.Itoa(d.AvailabilityOmitted)+" subjects beyond the first "+strconv.Itoa(availabilitySubjectCap)+" per environment were not read")
	}
	if d.AvailabilityPageFailed > 0 {
		parts = append(parts, "a page failed in "+strconv.Itoa(d.AvailabilityPageFailed)+" environments; only the subjects read before it are included")
	}
	if d.AvailabilityEnvsOmitted > 0 {
		parts = append(parts, strconv.Itoa(d.AvailabilityEnvsOmitted)+" environments beyond the first "+strconv.Itoa(availabilityEnvCap)+" were not read")
	}
	return joinNotes(parts...)
}

func joinNotes(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += "; "
		}
		out += p
	}
	return out
}

// availabilitySubjectCap bounds the subjects one environment contributes, so a fleet of
// many thousand pods cannot turn one report into hundreds of requests.
const availabilitySubjectCap = 5000

// availabilityPageSize is the host route's largest page.
const availabilityPageSize = 100

// pagesResult is one environment's read: the subjects, how many the cap left out, whether a
// later page failed, and the note when the first read failed.
type pagesResult struct {
	subjects   []availabilitySubject
	omitted    int
	pageFailed bool
	note       string
}

// availabilityPages reads every page of one environment's subjects up to the cap.
func availabilityPages(ctx context.Context, api *hostAPI, envID string) pagesResult {
	var res pagesResult
	total := 0
	for page := 1; ; page++ {
		var p struct {
			Items []availabilitySubject `json:"items"`
			Total int                   `json:"total"`
		}
		ok, note := api.doGet(ctx, "/api/availability/subjects", map[string]string{
			"env": envID, "per_page": strconv.Itoa(availabilityPageSize), "page": strconv.Itoa(page),
		}, &p)
		if !ok {
			if page == 1 {
				return pagesResult{note: note}
			}
			// A later page failing still leaves the rows read so far, reported as a failure
			// rather than as the cap.
			res.pageFailed = true
			res.omitted = max(total-len(res.subjects), 0)
			return res
		}
		total = p.Total
		res.subjects = append(res.subjects, p.Items...)
		if len(p.Items) == 0 || len(res.subjects) >= total {
			return res
		}
		if len(res.subjects) >= availabilitySubjectCap {
			res.omitted = total - len(res.subjects)
			return res
		}
	}
}

func projectAvailability(d *integrationsData, add func(map[string]any) bool) {
	for _, r := range d.Availability {
		if !add(map[string]any{
			"environment": r.Environment, "subject_type": r.SubjectType, "subject": r.Subject, "group": r.Group,
			"status": r.Status, "since": r.Since, "uptime_24h": r.Uptime24h, "uptime_7d": r.Uptime7d, "uptime_30d": r.Uptime30d,
		}) {
			return
		}
	}
}

// buildAvailabilityHistory is the availability report's measured-uptime section: the
// subjects least available over 30 days first, since those are the ones a reader acts on.
func buildAvailabilityHistory(b *buildCtx) []Section {
	if !b.snap.available(srcAvailability) {
		return nil
	}
	rows := b.snap.Integrations.Availability
	sec := section(Tactical, "Measured availability")
	if short := availabilityShortfall(&b.snap.Integrations); short != "" {
		sec.Blocks = append(sec.Blocks, callout(StatusWarn, "Not every subject was read", short+"."))
	}
	if len(rows) == 0 {
		sec.Blocks = append(sec.Blocks, para("No availability history has been recorded yet."))
		return []Section{sec}
	}
	sorted := make([]availabilityRow, len(rows))
	copy(sorted, rows)
	sortByWorst30d(sorted)
	pct := func(v *float64) Cell {
		if v == nil {
			return cell("no data")
		}
		return cellStatus(fmtPercent(*v), thresholdStatus(*v, 99.5, 98))
	}
	below := 0
	table30 := [][]Cell{}
	for _, r := range sorted {
		if r.Uptime30d != nil && *r.Uptime30d < 99.5 {
			below++
		}
		if len(table30) < 40 {
			table30 = append(table30, []Cell{cell(r.Environment), cell(r.SubjectType), cell(r.Subject), cell(r.Status),
				pct(r.Uptime24h), pct(r.Uptime7d), pct(r.Uptime30d)})
		}
	}
	sec.Blocks = append(sec.Blocks,
		para("How long each container, environment and plugin subject was up, recorded from state changes rather than sampled. Time McHarbor was not watching is left out of every figure."),
		kpis(KPI{Label: "Subjects", Value: fmtInt(len(rows))},
			KPI{Label: "Below 99.5% over 30 days", Value: fmtInt(below), Target: "0", Status: countStatus(below, 0, 3)}),
		table([]Column{{Label: "Environment", Width: 2}, {Label: "Type", Width: 1}, {Label: "Subject", Width: 3}, {Label: "Now", Width: 1},
			{Label: "24 h", Width: 1, Align: "right"}, {Label: "7 d", Width: 1, Align: "right"}, {Label: "30 d", Width: 1, Align: "right"}},
			table30, "", ""))
	return []Section{sec}
}

// sortByWorst30d orders rows by 30-day availability, lowest first; no data sorts last.
func sortByWorst30d(rows []availabilityRow) {
	key := func(r availabilityRow) float64 {
		if r.Uptime30d == nil {
			return 101
		}
		return *r.Uptime30d
	}
	sort.SliceStable(rows, func(i, j int) bool { return key(rows[i]) < key(rows[j]) })
}
