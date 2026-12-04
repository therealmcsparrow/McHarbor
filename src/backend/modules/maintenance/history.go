// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// History source values: how a maintenance period began.
const (
	// HistoryManual is a period an operator opened with no end time.
	HistoryManual = "manual"
	// HistoryTimed is a period an operator opened with an end time.
	HistoryTimed = "timed"
	// HistoryWindow is a period a scheduled window opened.
	HistoryWindow = "window"
)

// ErrInvalidRange is returned for a from or to filter that is not an RFC 3339 time.
var ErrInvalidRange = errors.New("from and to must be RFC 3339 times")

// noDrainNote is what a window records when its creator can no longer drain, so the operator
// learns why a drain they asked for did not run.
const noDrainNote = "the window's creator no longer holds environments.maintenance, so the drain was skipped"

// DrainAuthorizer re-checks, at the moment a window fires, that the operator who created it may
// still run maintenance on the environment. Declared as an interface so a test can stand in for rbac.
type DrainAuthorizer interface {
	CanMaintain(ctx context.Context, userID, envID string) (bool, error)
}

// HistoryItem is one maintenance period. EndedAt is null while the period is active.
type HistoryItem struct {
	ID              string  `json:"id"`
	EnvironmentID   string  `json:"environmentId"`
	EnvironmentName string  `json:"environmentName"`
	StartedAt       string  `json:"startedAt"`
	EndedAt         *string `json:"endedAt"`
	Reason          string  `json:"reason"`
	StartedBy       string  `json:"startedBy"`
	EndedBy         string  `json:"endedBy"`
	Source          string  `json:"source"`
	Drained         bool    `json:"drained"`
	Moved           int     `json:"moved"`
	Failed          int     `json:"failed"`
	Restored        int     `json:"restored"`
	RestoreFailed   int     `json:"restoreFailed"`
	DrainNote       string  `json:"drainNote,omitempty"`
}

// HistoryPage is the answer of the history route.
type HistoryPage struct {
	Items []HistoryItem `json:"items"`
	Total int           `json:"total"`
}

// HistoryFilter narrows a history query. EnvIDs is the allow-list of environments the caller may
// view; an empty list matches nothing.
type HistoryFilter struct {
	From, To string
	EnvIDs   []string
	Limit    int
	Offset   int
}

const historySelect = `SELECT h.id, h.environment_id, COALESCE(e.name, h.environment_name), h.started_at, h.ended_at,
	h.reason, h.started_by_name, h.ended_by, h.source, h.drained, h.drain_moved, h.drain_failed, h.restore_moved, h.restore_failed, h.drain_note
	FROM maintenance_history h LEFT JOIN environments e ON e.id = h.environment_id `

const historyOrder = ` ORDER BY h.started_at DESC, h.id DESC LIMIT ? OFFSET ?`

func historySource(source, until string) string {
	switch {
	case source == SourceSchedule:
		return HistoryWindow
	case until != "":
		return HistoryTimed
	}
	return HistoryManual
}

func (s *Service) openHistory(ctx context.Context, envID, name, reason string, actor Actor, source string) {
	id := xid.New().String()
	stamp := s.now().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO maintenance_history
		(id, environment_id, environment_name, started_at, reason, started_by_id, started_by_name, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, envID, name, stamp, reason, actor.ID, actor.Username, source); err != nil {
		s.logger.Warn("maintenance: recording the history row failed", "environment", envID, "error", err)
		return
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_state SET history_id = ? WHERE environment_id = ?`, id, envID); err != nil {
		s.logger.Warn("maintenance: linking the history row failed", "environment", envID, "error", err)
	}
}

// updateHistory follows a change to the running period's reason or end time.
func (s *Service) updateHistory(ctx context.Context, envID, reason, until string) {
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_history SET reason = ?,
		source = CASE WHEN source = 'manual' AND ? <> '' THEN 'timed' ELSE source END
		WHERE environment_id = ? AND ended_at IS NULL`, reason, until, envID); err != nil {
		s.logger.Warn("maintenance: updating the history row failed", "environment", envID, "error", err)
	}
}

// recordDrain keeps the latest drain's counts on the running period.
func (s *Service) recordDrain(ctx context.Context, envID string, rep DrainReport) {
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_history SET drained = 1, drain_moved = ?, drain_failed = ?
		WHERE environment_id = ? AND ended_at IS NULL`, rep.Moves(), rep.Failures(), envID); err != nil {
		s.logger.Warn("maintenance: recording the drain in history failed", "environment", envID, "error", err)
	}
}

func (s *Service) noteHistory(ctx context.Context, envID, note string) {
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_history SET drain_note = ? WHERE environment_id = ? AND ended_at IS NULL`, note, envID); err != nil {
		s.logger.Warn("maintenance: recording the drain note failed", "environment", envID, "error", err)
	}
}

// closeHistory ends the running period; every exit path reaches it through Exit.
func (s *Service) closeHistory(ctx context.Context, envID string, actor Actor, restore *DrainReport) {
	by := actor.Username
	if by == "" {
		by = SystemActor.Username
	}
	moved, failed := 0, 0
	if restore != nil {
		moved, failed = restore.Moves(), restore.Failures()
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE maintenance_history SET ended_at = ?, ended_by = ?, restore_moved = ?, restore_failed = ?
		WHERE environment_id = ? AND ended_at IS NULL`, s.now().Format(time.RFC3339), by, moved, failed, envID); err != nil {
		s.logger.Warn("maintenance: closing the history row failed", "environment", envID, "error", err)
	}
}

// windowDrainUser returns the creator a window's drain runs as, or a note saying why there is none.
func (s *Service) windowDrainUser(ctx context.Context, w Window) (*auth.User, string) {
	if s.authz == nil || w.CreatedByID == "" {
		return nil, noDrainNote
	}
	ok, err := s.authz.CanMaintain(ctx, w.CreatedByID, w.EnvironmentID)
	if err != nil {
		s.logger.Warn("maintenance: re-checking the window creator failed", "window", w.ID, "error", err)
		return nil, noDrainNote
	}
	if !ok {
		return nil, noDrainNote
	}
	return &auth.User{ID: w.CreatedByID, Username: w.CreatedBy}, ""
}

// HistoryEnvironments lists every environment that has a history row, so the handler can keep
// the ones the caller may view before the paged query runs.
func (s *Service) HistoryEnvironments(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT environment_id FROM maintenance_history LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing history environments: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning history environment: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func normalizeTime(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", ErrInvalidRange
	}
	return t.UTC().Format(time.RFC3339), nil
}

// ParseRange validates the from and to filters of a history query.
func ParseRange(from, to string) (string, string, error) {
	f, err := normalizeTime(from)
	if err != nil {
		return "", "", err
	}
	t, err := normalizeTime(to)
	if err != nil {
		return "", "", err
	}
	return f, t, nil
}

// History returns the periods that overlap [From, To] on the allowed environments, newest first.
func (s *Service) History(ctx context.Context, f HistoryFilter) (HistoryPage, error) {
	page := HistoryPage{Items: []HistoryItem{}}
	if len(f.EnvIDs) == 0 {
		return page, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(f.EnvIDs)), ",")
	where := `WHERE h.environment_id IN (` + marks + `)`
	args := make([]any, 0, len(f.EnvIDs)+4)
	for _, id := range f.EnvIDs {
		args = append(args, id)
	}
	if f.To != "" {
		where += ` AND h.started_at <= ?`
		args = append(args, f.To)
	}
	if f.From != "" {
		where += ` AND (h.ended_at IS NULL OR h.ended_at >= ?)`
		args = append(args, f.From)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM maintenance_history h `+where, args...).Scan(&page.Total); err != nil { // SQL identifier: where is built from literals above
		return page, fmt.Errorf("counting maintenance history: %w", err)
	}
	args = append(args, f.Limit, f.Offset)
	query := historySelect + where + historyOrder // SQL identifier: where is built from literals above
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return page, fmt.Errorf("listing maintenance history: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	for rows.Next() {
		var it HistoryItem
		var drained int
		if err := rows.Scan(&it.ID, &it.EnvironmentID, &it.EnvironmentName, &it.StartedAt, &it.EndedAt, &it.Reason, &it.StartedBy,
			&it.EndedBy, &it.Source, &drained, &it.Moved, &it.Failed, &it.Restored, &it.RestoreFailed, &it.DrainNote); err != nil {
			return page, fmt.Errorf("scanning maintenance history: %w", err)
		}
		it.Drained = drained != 0
		page.Items = append(page.Items, it)
	}
	return page, rows.Err()
}
