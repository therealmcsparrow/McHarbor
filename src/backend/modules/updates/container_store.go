// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// defaultPolicySchedule is the stored schedule when a client sends none: 03:00 daily.
const defaultPolicySchedule = "0 3 * * *"

// validCron accepts an empty schedule, which Create replaces with the default.
func validCron(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || cronspec.Valid(s)
}

// enabledPolicies lists the policies the scheduler considers each minute.
func (s *Service) enabledPolicies(ctx context.Context) ([]Policy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+policyColumns+` FROM update_policies WHERE enabled = 1 ORDER BY name ASC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing enabled update policies: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []Policy
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning policy row: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// firstSeen is when this policy first recorded candidate for container, or the
// zero time when it never has; the release cooldown counts from it.
func (s *Service) firstSeen(ctx context.Context, policyID, container, candidate string) (time.Time, error) {
	var first sql.NullString
	if err := s.db.QueryRowContext(ctx,
		`SELECT MIN(executed_at) FROM update_history WHERE policy_id = ? AND container = ? AND new_image = ?`,
		policyID, container, candidate).Scan(&first); err != nil {
		return time.Time{}, fmt.Errorf("reading first-seen time: %w", err)
	}
	if !first.Valid || first.String == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, first.String)
	if err != nil {
		return time.Time{}, fmt.Errorf("parsing first-seen time %q: %w", first.String, err)
	}
	return t.UTC(), nil
}

// rolledBackBefore reports whether the newest outcome this policy recorded for container and
// candidate was a rollback. The skips it writes for that digest are passed over, so the hold
// lasts until an operator applies it or a newer digest replaces it.
func (s *Service) rolledBackBefore(ctx context.Context, policyID, container, candidate string) (bool, error) {
	var status string
	err := s.db.QueryRowContext(ctx,
		`SELECT status FROM update_history WHERE policy_id = ? AND container = ? AND new_image = ?
		 AND COALESCE(reason, '') <> ? ORDER BY executed_at DESC, id DESC LIMIT 1`,
		policyID, container, candidate, ReasonRolledBackPreviously).Scan(&status)
	if errNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the last outcome of %s: %w", candidate, err)
	}
	return status == "rolled_back", nil
}

// historyRow returns one history row of policyID.
func (s *Service) historyRow(ctx context.Context, policyID, historyID string) (*UpdateHistory, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+historyColumns+` FROM update_history WHERE policy_id = ? AND id = ? LIMIT 1`, policyID, historyID)
	if err != nil {
		return nil, fmt.Errorf("reading update history row: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, errHistoryNotFound
	}
	uh, err := scanHistory(rows)
	if err != nil {
		return nil, fmt.Errorf("scanning history row: %w", err)
	}
	return &uh, nil
}

// parseHistoryDetail reads the runner's JSON from a message column and returns
// nil for anything else, such as free text from an older writer.
func parseHistoryDetail(message string) *HistoryDetail {
	if !strings.HasPrefix(strings.TrimSpace(message), "{") {
		return nil
	}
	var d HistoryDetail
	if err := json.Unmarshal([]byte(message), &d); err != nil || d.Reason == "" {
		return nil
	}
	return &d
}
