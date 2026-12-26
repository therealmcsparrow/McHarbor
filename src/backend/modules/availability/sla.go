// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
)

// ErrTargetRange refuses a target that is not a percentage above 0 and up to 100.
var ErrTargetRange = errors.New("availability: target outside 0..100 percent")

// ErrTargetEmpty refuses a write that sets neither target; clearing is a delete.
var ErrTargetEmpty = errors.New("availability: no target given")

// Where a subject's targets come from.
const (
	SLASourceSubject = "subject"
	SLASourceType    = "type"
)

// defaultSLADays is the window an allowance covers unless the caller asks for another.
const defaultSLADays = 30

// maxSLAPage bounds one page of the SLA list, which a report reads whole.
const maxSLAPage = 500

// SLATarget is the pair of percentages promised for one subject, or for every subject of a
// type when SubjectID is empty. Uptime counts running time, degraded included; Availability
// counts only time that was running and healthy.
type SLATarget struct {
	EnvironmentID      string   `json:"environmentId"`
	SubjectType        string   `json:"subjectType"`
	SubjectID          string   `json:"subjectId"`
	UptimeTarget       *float64 `json:"uptimeTarget"`
	AvailabilityTarget *float64 `json:"availabilityTarget"`
	UpdatedBy          string   `json:"updatedBy"`
	UpdatedAt          string   `json:"updatedAt"`
}

// SLATargetInput is the body of a target write; a null leaves that figure without a target.
type SLATargetInput struct {
	UptimeTarget       *float64 `json:"uptimeTarget"`
	AvailabilityTarget *float64 `json:"availabilityTarget"`
}

// SLAFigure is one percentage against its target. AllowedSeconds is what the target permits
// over the whole window and UsedSeconds what was spent of it; time nobody observed is never spent.
type SLAFigure struct {
	Target         *float64 `json:"target"`
	Percent        *float64 `json:"percent"`
	AllowedSeconds int64    `json:"allowedSeconds"`
	UsedSeconds    int64    `json:"usedSeconds"`
	Met            *bool    `json:"met"`
}

// SLAStatus is one subject's standing against its targets. Source is empty without any.
type SLAStatus struct {
	EnvironmentID   string    `json:"environmentId"`
	SubjectType     string    `json:"subjectType"`
	SubjectID       string    `json:"subjectId"`
	SubjectName     string    `json:"subjectName"`
	Status          string    `json:"status"`
	Source          string    `json:"source"`
	WindowSeconds   int64     `json:"windowSeconds"`
	ObservedSeconds int64     `json:"observedSeconds"`
	TrackedSince    string    `json:"trackedSince,omitempty"`
	Uptime          SLAFigure `json:"uptime"`
	Availability    SLAFigure `json:"availability"`
}

// slaWindow is the days UTC days ending with today, the same days a status page draws, so
// both surfaces spend the same allowance.
func slaWindow(days int, now time.Time) (from, to time.Time) {
	now = now.UTC()
	first := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	return first, first.AddDate(0, 0, days)
}

func validateTargets(in SLATargetInput) error {
	if in.UptimeTarget == nil && in.AvailabilityTarget == nil {
		return ErrTargetEmpty
	}
	for _, t := range []*float64{in.UptimeTarget, in.AvailabilityTarget} {
		if t != nil && (math.IsNaN(*t) || *t <= 0 || *t > 100) {
			return ErrTargetRange
		}
	}
	return nil
}

// slaFigure measures used against what target permits in window. A subject with no observed
// time has no verdict, so a target set on something never seen does not read as kept.
func slaFigure(target, percent *float64, used int64, window time.Duration) SLAFigure {
	f := SLAFigure{Target: target, Percent: percent, UsedSeconds: used}
	if target == nil {
		return f
	}
	f.AllowedSeconds = int64(math.Round(window.Seconds() * (100 - *target) / 100))
	if percent != nil {
		met := used <= f.AllowedSeconds
		f.Met = &met
	}
	return f
}

// targetIndex answers which targets apply to a subject: its own row, else its type's default.
type targetIndex map[[3]string]SLATarget

func indexTargets(list []SLATarget) targetIndex {
	out := make(targetIndex, len(list))
	for _, t := range list {
		out[[3]string{t.EnvironmentID, t.SubjectType, t.SubjectID}] = t
	}
	return out
}

func (ix targetIndex) effective(envID, subjType, subjID string) (SLATarget, string) {
	if t, ok := ix[[3]string{envID, subjType, subjID}]; ok && subjID != "" {
		return t, SLASourceSubject
	}
	if t, ok := ix[[3]string{envID, subjType, ""}]; ok {
		return t, SLASourceType
	}
	return SLATarget{}, ""
}

func buildSLA(spans []Span, t SLATarget, source string, from, to, now time.Time) SLAStatus {
	u := computeUptime(spans, from, to, now)
	window := to.Sub(from)
	return SLAStatus{
		Source: source, WindowSeconds: int64(window / time.Second), ObservedSeconds: u.ObservedSeconds, TrackedSince: u.TrackedSince,
		Uptime:       slaFigure(t.UptimeTarget, u.AvailabilityPercent, u.DownSeconds, window),
		Availability: slaFigure(t.AvailabilityTarget, u.HealthPercent, u.DownSeconds+u.DegradedSeconds, window),
	}
}

// burn is the share of the allowance spent, the larger of the two figures; it orders the
// list so what is closest to breaking its promise comes first.
func (s SLAStatus) burn() float64 {
	worst := -1.0
	for _, f := range []SLAFigure{s.Uptime, s.Availability} {
		if f.Target == nil || f.Percent == nil {
			continue
		}
		b := float64(f.UsedSeconds) / math.Max(float64(f.AllowedSeconds), 1)
		worst = math.Max(worst, b)
	}
	return worst
}

// SLA lists how each subject of types stands against its targets, worst first. A subject that
// is gone is left out unless it has targets of its own, so replaced pods do not bury the live ones.
// A subjID narrows the list to that one subject.
func (s *Service) SLA(ctx context.Context, envID string, types []string, subjID string, from, to time.Time) ([]SLAStatus, error) {
	allowed := make(map[string]bool, len(types))
	for _, t := range types {
		allowed[t] = true
	}
	targets, err := s.store.SLATargets(ctx, envID)
	if err != nil {
		return nil, err
	}
	keys, err := s.store.slaSubjects(ctx, envID, targets)
	if err != nil {
		return nil, err
	}
	ix, now := indexTargets(targets), s.now()
	out := []SLAStatus{}
	for _, k := range keys {
		if !allowed[k.typ] || (subjID != "" && k.id != subjID) {
			continue
		}
		spans, err := s.store.Spans(ctx, envID, k.typ, k.id, from, to)
		if err != nil {
			return nil, err
		}
		if len(spans) == 0 {
			continue
		}
		t, source := ix.effective(envID, k.typ, k.id)
		last := spans[len(spans)-1]
		if last.EndedAt != nil && source != SLASourceSubject {
			continue
		}
		st := buildSLA(spans, t, source, from, to, now)
		st.EnvironmentID, st.SubjectType, st.SubjectID, st.SubjectName, st.Status = envID, k.typ, k.id, last.SubjectName, last.Status
		if last.EndedAt != nil {
			st.Status = "gone"
		}
		out = append(out, st)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := out[i].burn(), out[j].burn(); a != b {
			return a > b
		}
		return out[i].SubjectName < out[j].SubjectName
	})
	return out, nil
}

// SetSLATarget stores the targets of a subject, or of its whole type when subjID is empty.
func (s *Service) SetSLATarget(ctx context.Context, envID, subjType, subjID string, in SLATargetInput, by string) error {
	if err := validateTargets(in); err != nil {
		return err
	}
	return s.store.SaveSLATarget(ctx, SLATarget{
		EnvironmentID: envID, SubjectType: subjType, SubjectID: subjID,
		UptimeTarget: in.UptimeTarget, AvailabilityTarget: in.AvailabilityTarget, UpdatedBy: by,
	})
}

// SLA answers for refs over the last days UTC days, in order; see readc.Reader.
func (r *Reader) SLA(ctx context.Context, refs []readc.Ref, days int, now time.Time) ([]readc.SLA, error) {
	from, to := slaWindow(min(max(days, 1), maxReadDays), now)
	byEnv := map[string]targetIndex{}
	out := make([]readc.SLA, 0, len(refs))
	for _, ref := range refs {
		ix, ok := byEnv[ref.EnvironmentID]
		if !ok {
			list, err := r.svc.store.SLATargets(ctx, ref.EnvironmentID)
			if err != nil {
				return nil, err
			}
			ix = indexTargets(list)
			byEnv[ref.EnvironmentID] = ix
		}
		t, source := ix.effective(ref.EnvironmentID, ref.SubjectType, ref.SubjectID)
		one := readc.SLA{Index: ref.Index}
		if source != "" {
			spans, err := r.svc.store.Spans(ctx, ref.EnvironmentID, ref.SubjectType, ref.SubjectID, from, to)
			if err != nil {
				return nil, err
			}
			st := buildSLA(spans, t, source, from, to, now)
			one.Uptime, one.Availability = allowanceOf(st.Uptime), allowanceOf(st.Availability)
		}
		out = append(out, one)
	}
	return out, nil
}

func allowanceOf(f SLAFigure) *readc.Allowance {
	if f.Target == nil || f.Percent == nil {
		return nil
	}
	return &readc.Allowance{Target: *f.Target, Percent: *f.Percent, AllowedSeconds: f.AllowedSeconds, UsedSeconds: f.UsedSeconds}
}
