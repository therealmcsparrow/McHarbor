// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"math"
	"sort"
	"time"
)

// maxPublicIncidents bounds the incident list a public page carries.
const maxPublicIncidents = 20

// Project builds the public body from a page and what the sources reported. It
// copies only the page title, description and each item's display name out of the
// page, so nothing else the operator stored can reach an anonymous reader.
func Project(page Page, health []TargetHealth, incidents []TargetIncident, now time.Time) PublicPage {
	byIndex := make(map[int]TargetHealth, len(health))
	for _, h := range health {
		byIndex[h.Index] = h
	}
	out := PublicPage{
		Title:       page.Title,
		Description: page.Description,
		Components:  make([]PublicComponent, 0, len(page.Items)),
		Incidents:   []PublicIncident{},
		GeneratedAt: now.UTC().Format(time.RFC3339),
	}
	states := make([]string, 0, len(page.Items))
	for i, item := range page.Items {
		c := projectComponent(item.DisplayName, byIndex[i], now)
		out.Components = append(out.Components, c)
		states = append(states, c.State)
	}
	out.State = worstState(states)
	if page.ShowIncidents {
		out.Incidents = projectIncidents(page, incidents)
	}
	return out
}

func projectComponent(name string, h TargetHealth, now time.Time) PublicComponent {
	byDay := make(map[string]DaySample, len(h.Days))
	for _, d := range h.Days {
		byDay[d.Date] = d
	}
	c := PublicComponent{Name: name, State: currentState(h.Current), Days: make([]PublicDay, 0, uptimeWindowDays)}
	var samples, running int
	for i := uptimeWindowDays - 1; i >= 0; i-- {
		date := utcDay(now.AddDate(0, 0, -i))
		d, ok := byDay[date]
		day := PublicDay{Date: date, State: StateUnknown}
		if ok && d.Samples > 0 {
			pct := percent(d.Running, d.Samples)
			day.UptimePercent = &pct
			day.State = dayState(pct, d.Unhealthy)
			samples += d.Samples
			running += d.Running
		}
		c.Days = append(c.Days, day)
	}
	if samples > 0 {
		pct := percent(running, samples)
		c.UptimePercent = &pct
	}
	return c
}

func projectIncidents(page Page, incidents []TargetIncident) []PublicIncident {
	sorted := append([]TargetIncident(nil), incidents...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].StartedAt > sorted[j].StartedAt })
	out := []PublicIncident{}
	for _, in := range sorted {
		if in.Index < 0 || in.Index >= len(page.Items) {
			continue
		}
		pi := PublicIncident{Component: page.Items[in.Index].DisplayName, Resolved: in.Resolved, StartedAt: in.StartedAt}
		if in.Resolved {
			pi.ResolvedAt = in.ResolvedAt
		}
		out = append(out, pi)
		if len(out) == maxPublicIncidents {
			break
		}
	}
	return out
}

func percent(part, whole int) float64 {
	return math.Round(float64(part)/float64(whole)*10000) / 100
}

func dayState(pct float64, unhealthy int) string {
	switch {
	case pct < 50:
		return StateOutage
	case pct < 99.5 || unhealthy > 0:
		return StateDegraded
	default:
		return StateOperational
	}
}

func currentState(current string) string {
	switch current {
	case "up":
		return StateOperational
	case "degraded":
		return StateDegraded
	case "down":
		return StateOutage
	default:
		return StateUnknown
	}
}

// worstState is the page's headline: the worst known component state, or unknown
// when nothing is known, so an empty or unmonitored page never claims to be healthy.
func worstState(states []string) string {
	rank := map[string]int{StateOperational: 1, StateDegraded: 2, StateOutage: 3}
	worst := StateUnknown
	for _, s := range states {
		if rank[s] > rank[worst] {
			worst = s
		}
	}
	return worst
}
