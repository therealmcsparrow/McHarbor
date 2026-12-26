// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"fmt"
	"math"
	"time"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
)

// PublicAllowance is one promised percentage as the public sees it: how many minutes it
// leaves free over the page's window and how many of them are used.
type PublicAllowance struct {
	TargetPercent  float64 `json:"targetPercent"`
	Percent        float64 `json:"percent"`
	AllowedMinutes int64   `json:"allowedMinutes"`
	UsedMinutes    int64   `json:"usedMinutes"`
	Met            bool    `json:"met"`
}

// PublicSLA is a component's allowances. Uptime counts running time, degraded included;
// availability counts only healthy time. A figure nobody set a target for is null.
type PublicSLA struct {
	Uptime       *PublicAllowance `json:"uptime"`
	Availability *PublicAllowance `json:"availability"`
}

// wholeMinutes rounds up, so a disruption shorter than a minute never reads as none.
func wholeMinutes(seconds int64) int64 { return (seconds + 59) / 60 }

func publicAllowance(a *readc.Allowance) *PublicAllowance {
	if a == nil {
		return nil
	}
	return &PublicAllowance{
		TargetPercent: a.Target, Percent: math.Round(a.Percent*1000) / 1000,
		AllowedMinutes: a.AllowedSeconds / 60, UsedMinutes: wholeMinutes(a.UsedSeconds), Met: a.UsedSeconds <= a.AllowedSeconds,
	}
}

func publicSLA(s readc.SLA) *PublicSLA {
	if s.Uptime == nil && s.Availability == nil {
		return nil
	}
	return &PublicSLA{Uptime: publicAllowance(s.Uptime), Availability: publicAllowance(s.Availability)}
}

// addMinutes writes each day's disrupted minutes onto the component's strip.
func addMinutes(c *PublicComponent, days []readc.Day) {
	byDate := make(map[string]readc.Day, len(days))
	for _, d := range days {
		byDate[d.Date] = d
	}
	for i := range c.Days {
		if d, ok := byDate[c.Days[i].Date]; ok {
			down, degraded := wholeMinutes(d.DownSeconds), wholeMinutes(d.DegradedSeconds)
			c.Days[i].DownMinutes, c.Days[i].DegradedMinutes = &down, &degraded
		}
	}
}

// refsOf names the items the availability history answers for. A stack is several
// containers, so it has neither a history of its own nor a target.
func refsOf(targets []Target) []readc.Ref {
	out := make([]readc.Ref, 0, len(targets))
	for _, t := range targets {
		if t.Kind == KindStack {
			continue
		}
		out = append(out, readc.Ref{Index: t.Index, EnvironmentID: t.EnvironmentID, SubjectType: t.Kind, SubjectID: t.Ref})
	}
	return out
}

// fillGaps gives a container the state and days its samples are missing from its recorded
// history, so a row cannot say "no data" beside the minutes that same history counted.
func fillGaps(health []TargetHealth, history []readc.Health) []TargetHealth {
	at := make(map[int]int, len(health))
	for i, h := range health {
		at[h.Index] = i
	}
	for _, one := range history {
		recorded := pluginHealth(one)
		i, ok := at[one.Index]
		if !ok {
			health = append(health, recorded)
			continue
		}
		h := &health[i]
		if h.Current == "" || h.Current == "unknown" {
			h.Current = recorded.Current
		}
		sampled := make(map[string]bool, len(h.Days))
		for _, d := range h.Days {
			sampled[d.Date] = d.Samples > 0
		}
		for _, d := range recorded.Days {
			if !sampled[d.Date] {
				h.Days = append(h.Days, d)
			}
		}
	}
	return health
}

// addHistory adds disrupted minutes and, when the operator switched them on, the SLA targets.
// history is what render already read for the same targets.
func (s *Service) addHistory(ctx context.Context, p Page, host, plugin []Target, history []readc.Health, out *PublicPage, now time.Time) error {
	if s.reader == nil {
		return nil
	}
	for _, h := range history {
		addMinutes(&out.Components[h.Index], h.Days)
	}
	refs := append(refsOf(host), refsOf(plugin)...)
	if !p.ShowTargets || len(refs) == 0 {
		return nil
	}
	list, err := s.reader.SLA(ctx, refs, uptimeWindowDays, now)
	if err != nil {
		return fmt.Errorf("reading SLA targets: %w", err)
	}
	for _, one := range list {
		out.Components[one.Index].SLA = publicSLA(one)
	}
	return nil
}
