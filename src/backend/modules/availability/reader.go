// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// maxReadDays bounds how far back a Health call reads, so one caller cannot ask for the table.
const maxReadDays = 400

// Reader answers the availability read contract from the span store.
type Reader struct{ svc *Service }

// NewReader returns the contract reader over svc.
func NewReader(svc *Service) *Reader { return &Reader{svc: svc} }

var _ readc.Reader = (*Reader)(nil)

// OpenSubjects lists the subjects of one type in one environment whose latest span is still open.
func (s *Store) OpenSubjects(ctx context.Context, envID, subjType string, limit int) ([]readc.Subject, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT subject_id, subject_name FROM availability_spans
		WHERE environment_id = ? AND subject_type = ? AND ended_at IS NULL
		GROUP BY subject_id, subject_name
		ORDER BY subject_name ASC, subject_id ASC
		LIMIT ?`, envID, subjType, limit)
	if err != nil {
		return nil, fmt.Errorf("listing open subjects: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []readc.Subject{}
	for rows.Next() {
		var sub readc.Subject
		if err := rows.Scan(&sub.ID, &sub.Name); err != nil {
			return nil, fmt.Errorf("scanning open subject: %w", err)
		}
		out = append(out, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading open subjects: %w", err)
	}
	return out, nil
}

// Subjects lists the subjects of subjectType in environmentID that are open now.
func (r *Reader) Subjects(ctx context.Context, environmentID, subjectType string, limit int) ([]readc.Subject, error) {
	if limit <= 0 {
		return []readc.Subject{}, nil
	}
	return r.svc.store.OpenSubjects(ctx, environmentID, subjectType, limit)
}

// Health returns each ref's status now and its last days, in the order of refs.
func (r *Reader) Health(ctx context.Context, refs []readc.Ref, days int, now time.Time) ([]readc.Health, error) {
	days = min(max(days, 1), maxReadDays)
	now = now.UTC()
	first := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	out := make([]readc.Health, 0, len(refs))
	for _, ref := range refs {
		h := readc.Health{Index: ref.Index, Current: StatusUnknown}
		spans, err := r.svc.store.Spans(ctx, ref.EnvironmentID, ref.SubjectType, ref.SubjectID, first, now)
		if err != nil {
			return nil, err
		}
		if latest, err := r.svc.store.latestSpan(ctx, ref.EnvironmentID, ref.SubjectType, ref.SubjectID); err == nil {
			if latest.EndedAt == nil {
				h.Current = latest.Status
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		for d := 0; d < days; d++ {
			from := first.AddDate(0, 0, d)
			u := computeUptime(spans, from, from.AddDate(0, 0, 1), now)
			if u.ObservedSeconds == 0 {
				continue
			}
			h.Days = append(h.Days, readc.Day{
				Date: from.Format("2006-01-02"), UpSeconds: u.UpSeconds,
				DegradedSeconds: u.DegradedSeconds, DownSeconds: u.DownSeconds,
			})
		}
		out = append(out, h)
	}
	return out, nil
}
