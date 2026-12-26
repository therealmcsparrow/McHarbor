// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// maxSLATargets bounds the target rows one environment reads.
const maxSLATargets = 10000

// SLATargets lists every target set in envID, type defaults included.
func (s *Store) SLATargets(ctx context.Context, envID string) ([]SLATarget, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT environment_id, subject_type, subject_id, uptime_target, availability_target, updated_by, updated_at
		FROM availability_sla_targets WHERE environment_id = ?
		ORDER BY subject_type ASC, subject_id ASC LIMIT ?`, envID, maxSLATargets)
	if err != nil {
		return nil, fmt.Errorf("listing SLA targets: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []SLATarget{}
	for rows.Next() {
		var t SLATarget
		var up, avail sql.NullFloat64
		if err := rows.Scan(&t.EnvironmentID, &t.SubjectType, &t.SubjectID, &up, &avail, &t.UpdatedBy, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning SLA target: %w", err)
		}
		t.UptimeTarget, t.AvailabilityTarget = floatPtr(up), floatPtr(avail)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading SLA targets: %w", err)
	}
	return out, nil
}

// slaSubjects lists the subjects open now and those with targets of their own. It never
// walks the closed history: a host that runs test containers has thousands of gone subjects.
func (s *Store) slaSubjects(ctx context.Context, envID string, targets []SLATarget) ([]subjectKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT subject_type, subject_id FROM availability_spans
		WHERE environment_id = ? AND ended_at IS NULL
		ORDER BY subject_type ASC, subject_id ASC LIMIT ?`, envID, maxSubjectsPerEnv)
	if err != nil {
		return nil, fmt.Errorf("listing open subjects: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	seen := map[subjectKey]bool{}
	var out []subjectKey
	for rows.Next() {
		var k subjectKey
		if err := rows.Scan(&k.typ, &k.id); err != nil {
			return nil, fmt.Errorf("scanning open subject: %w", err)
		}
		seen[k] = true
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading open subjects: %w", err)
	}
	for _, t := range targets {
		if k := (subjectKey{typ: t.SubjectType, id: t.SubjectID}); t.SubjectID != "" && !seen[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

func floatPtr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	return &v.Float64
}

// SaveSLATarget writes t over any row for the same subject. It retries a lost race, so two
// first writes of one target leave one row rather than an error.
func (s *Store) SaveSLATarget(ctx context.Context, t SLATarget) error {
	now := formatTime(time.Now())
	return s.withRetry(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE availability_sla_targets
			SET uptime_target = ?, availability_target = ?, updated_by = ?, updated_at = ?
			WHERE environment_id = ? AND subject_type = ? AND subject_id = ?`,
			t.UptimeTarget, t.AvailabilityTarget, t.UpdatedBy, now, t.EnvironmentID, t.SubjectType, t.SubjectID)
		if err != nil {
			return fmt.Errorf("updating SLA target: %w", err)
		}
		if db.RowsAffected(res) > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO availability_sla_targets
			(id, environment_id, subject_type, subject_id, uptime_target, availability_target, updated_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), t.EnvironmentID, t.SubjectType, t.SubjectID, t.UptimeTarget, t.AvailabilityTarget, t.UpdatedBy, now, now); err != nil {
			return fmt.Errorf("inserting SLA target: %w", err)
		}
		return nil
	})
}

// DeleteSLATarget removes one target row and reports whether there was one.
func (s *Store) DeleteSLATarget(ctx context.Context, envID, subjType, subjID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM availability_sla_targets
		WHERE environment_id = ? AND subject_type = ? AND subject_id = ?`, envID, subjType, subjID)
	if err != nil {
		return false, fmt.Errorf("deleting SLA target: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}
