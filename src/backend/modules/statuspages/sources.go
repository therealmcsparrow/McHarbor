// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"sort"
	"time"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// HealthSource reads container health history. It is a consumer-side interface
// because this module may not import the containers module.
type HealthSource interface {
	// Health returns, for each target, the current state and the last days of samples.
	Health(ctx context.Context, targets []Target, days int, now time.Time) ([]TargetHealth, error)
}

// IncidentSource reads incidents from the incidents module through its contract.
type IncidentSource = spc.IncidentSource

// Source is one availability-source declaration as a status page sees it: the item kind
// it adds, its label in the declaring plugin's namespace, and the key that reads it.
type Source struct {
	Kind       string `json:"kind"`
	LabelKey   string `json:"labelKey"`
	LabelNS    string `json:"labelNs"`
	Permission string `json:"-"`
	// Allowed is set per caller by Service.Sources: false means a loaded plugin declares the
	// kind but the caller lacks its read key there, so the editor can say so.
	Allowed bool `json:"allowed"`
}

// SourceDirectory lists the item kinds loaded plugins declare. It is consumer-side so
// this module never learns which plugin declares which kind.
type SourceDirectory interface {
	// Source returns the declaration of kind, and false when no loaded plugin declares it.
	Source(kind string) (Source, bool)
	// Sources returns every declaration.
	Sources() []Source
}

// SourceSubject is one service the editor's picker offers for a plugin kind.
type SourceSubject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// hostKind says whether kind is one the host owns, which a plugin declaration may never replace.
func hostKind(kind string) bool {
	return kind == KindStack || kind == KindContainer || kind == "environment"
}

type capsDirectory struct{ reg *plugincaps.Registry }

// NewSourceDirectory returns the directory over a plugin capability registry.
func NewSourceDirectory(reg *plugincaps.Registry) SourceDirectory { return capsDirectory{reg: reg} }

func (d capsDirectory) Source(kind string) (Source, bool) {
	if d.reg == nil || hostKind(kind) {
		return Source{}, false
	}
	c, ok := d.reg.AvailabilitySource(kind)
	if !ok {
		return Source{}, false
	}
	return Source{Kind: c.SubjectType, LabelKey: c.LabelKey, LabelNS: c.LabelNS, Permission: c.Permission}, true
}

func (d capsDirectory) Sources() []Source {
	if d.reg == nil {
		return nil
	}
	out := []Source{}
	for _, c := range d.reg.AvailabilitySources() {
		if hostKind(c.SubjectType) {
			continue
		}
		out = append(out, Source{Kind: c.SubjectType, LabelKey: c.LabelKey, LabelNS: c.LabelNS, Permission: c.Permission})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// pluginHealth maps what the availability reader returns onto the day samples the public
// projection reads: observed seconds are the samples, up and degraded seconds count as
// running, and degraded seconds as unhealthy, as a container's samples do.
func pluginHealth(h readc.Health) TargetHealth {
	out := TargetHealth{Index: h.Index, Current: h.Current, Days: make([]DaySample, 0, len(h.Days))}
	for _, d := range h.Days {
		seen := d.UpSeconds + d.DegradedSeconds + d.DownSeconds
		if seen <= 0 {
			continue
		}
		out.Days = append(out.Days, DaySample{
			Date: d.Date, Samples: int(seen), Running: int(d.UpSeconds + d.DegradedSeconds), Unhealthy: int(d.DegradedSeconds),
		})
	}
	return out
}
