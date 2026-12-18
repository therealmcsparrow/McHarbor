// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"time"
)

// maxWindow caps a read at a year, so a hand-written query cannot scan the whole table.
const maxWindow = 366 * 24 * time.Hour

// Service answers the read questions over the span table and owns the writers' store.
type Service struct {
	db    *sql.DB
	store *Store
	now   func() time.Time
}

// NewService returns the availability service over database.
func NewService(database *sql.DB) *Service {
	return &Service{db: database, store: NewStore(database), now: time.Now}
}

// Store is the writers' handle on the span table.
func (s *Service) Store() *Store { return s.store }

// Uptime returns the time one subject spent in each status in [from, to).
func (s *Service) Uptime(ctx context.Context, envID, subjType, subjID string, from, to time.Time) (Uptime, error) {
	spans, err := s.store.Spans(ctx, envID, subjType, subjID, from, to)
	if err != nil {
		return Uptime{}, err
	}
	u := computeUptime(spans, from, to, s.now())
	if u.FirstSeen, err = s.store.FirstSeen(ctx, envID, subjType, subjID); err != nil {
		return Uptime{}, err
	}
	return u, nil
}

// Timeline returns buckets fixed-width slices of [from, to) for one subject.
func (s *Service) Timeline(ctx context.Context, envID, subjType, subjID string, from, to time.Time, buckets int) (Timeline, error) {
	spans, err := s.store.Spans(ctx, envID, subjType, subjID, from, to)
	if err != nil {
		return Timeline{}, err
	}
	return Timeline{
		SubjectType: subjType, SubjectID: subjID,
		From: formatTime(from), To: formatTime(to),
		Buckets: bucketTimeline(spans, from, to, s.now(), buckets),
	}, nil
}

// Subjects lists one page of an environment's subjects with their current status and
// their 24 h, 7 d and 30 d availability. A subject with no open span is reported gone.
func (s *Service) Subjects(ctx context.Context, envID string, types []string, page, perPage int) ([]SubjectSummary, int64, error) {
	rows, total, err := s.store.Subjects(ctx, envID, types, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	now := s.now()
	monthAgo := now.Add(-30 * 24 * time.Hour)
	out := make([]SubjectSummary, 0, len(rows))
	for _, r := range rows {
		spans, err := s.store.Spans(ctx, envID, r.SubjectType, r.SubjectID, monthAgo, now)
		if err != nil {
			return nil, 0, err
		}
		sum := SubjectSummary{
			SubjectType: r.SubjectType, SubjectID: r.SubjectID, SubjectName: r.SubjectName,
			GroupKey: r.GroupKey, Status: r.Status, Detail: r.Detail, Since: r.StartedAt,
			FirstSeen: r.firstSeen, EnvironmentID: r.EnvironmentID,
			Uptime24h: computeUptime(spans, now.Add(-24*time.Hour), now, now).AvailabilityPercent,
			Uptime7d:  computeUptime(spans, now.Add(-7*24*time.Hour), now, now).AvailabilityPercent,
			Uptime30d: computeUptime(spans, monthAgo, now, now).AvailabilityPercent,
		}
		if r.EndedAt != nil {
			sum.Status, sum.Detail, sum.Since = "gone", "", *r.EndedAt
		}
		out = append(out, sum)
	}
	return out, total, nil
}

// spanBounds returns a span's start and end, an open span ending at now.
func spanBounds(sp Span, now time.Time) (time.Time, time.Time, bool) {
	start, err := parseTime(sp.StartedAt)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	end := now
	if sp.EndedAt != nil {
		if end, err = parseTime(*sp.EndedAt); err != nil {
			return time.Time{}, time.Time{}, false
		}
	}
	return start, end, true
}

// computeUptime sums the seconds each status covers inside [from, to), clipping every
// span to the window and running an open one to now. Unknown time is counted but
// excluded from both percentages, which are nil when nothing was observed. The elapsed
// window no span covers is reported as untracked, so a strip with three hours of history
// never reads as thirty clean days.
func computeUptime(spans []Span, from, to, now time.Time) Uptime {
	u := Uptime{From: formatTime(from), To: formatTime(to)}
	if now.Before(to) {
		to = now
	}
	var tracked int64
	var since time.Time
	for _, sp := range spans {
		start, end, ok := spanBounds(sp, now)
		if !ok {
			continue
		}
		if start.After(from) && start.Before(to) {
			u.Transitions++
		}
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		if !end.After(start) {
			continue
		}
		secs := int64(end.Sub(start) / time.Second)
		tracked += secs
		if since.IsZero() || start.Before(since) {
			since = start
		}
		switch sp.Status {
		case StatusUp:
			u.UpSeconds += secs
		case StatusDegraded:
			u.DegradedSeconds += secs
		case StatusDown:
			u.DownSeconds += secs
		default:
			u.UnknownSeconds += secs
		}
	}
	observed := u.UpSeconds + u.DegradedSeconds + u.DownSeconds
	u.ObservedSeconds = observed
	if elapsed := int64(to.Sub(from) / time.Second); elapsed > tracked {
		u.UntrackedSeconds = elapsed - tracked
	}
	if !since.IsZero() {
		u.TrackedSince = formatTime(since)
	}
	if observed > 0 {
		avail := float64(u.UpSeconds+u.DegradedSeconds) / float64(observed) * 100
		health := float64(u.UpSeconds) / float64(observed) * 100
		u.AvailabilityPercent, u.HealthPercent = &avail, &health
	}
	return u
}

// statusRank orders statuses for a bucket: a bucket shows the worst it saw, and unknown
// outranks up so a partly observed bucket is never painted as a clean one.
func statusRank(s string) int {
	switch s {
	case StatusDown:
		return 4
	case StatusDegraded:
		return 3
	case StatusUnknown:
		return 2
	case StatusUp:
		return 1
	}
	return 0
}

// bucketTimeline cuts [from, to) into n equal buckets and gives each the worst status
// of the spans overlapping it, with that span's detail. Time after now is not observed.
func bucketTimeline(spans []Span, from, to, now time.Time, n int) []TimelineBucket {
	width := to.Sub(from) / time.Duration(n)
	out := make([]TimelineBucket, n)
	for i := range out {
		bFrom := from.Add(time.Duration(i) * width)
		bTo := bFrom.Add(width)
		if i == n-1 {
			bTo = to
		}
		out[i] = TimelineBucket{From: formatTime(bFrom), To: formatTime(bTo)}
		for _, sp := range spans {
			start, end, ok := spanBounds(sp, now)
			if !ok || !start.Before(bTo) || !end.After(bFrom) || !start.Before(end) {
				continue
			}
			if statusRank(sp.Status) >= statusRank(out[i].Status) {
				out[i].Status, out[i].Detail = sp.Status, sp.Detail
			}
		}
	}
	return out
}
