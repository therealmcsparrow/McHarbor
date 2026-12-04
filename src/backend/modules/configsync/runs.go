// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// Run modes and outcomes stored in config_sync_runs.
const (
	RunModePlan  = "plan"
	RunModeApply = "apply"

	RunSuccess = "success"
	RunFailed  = "failed"
	// RunRefused is an apply the server declined before touching anything: a stale fingerprint or an invalid plan.
	RunRefused = "refused"
	RunError   = "error"
)

// Run is one recorded configuration-as-code apply. Reports read it instead of
// parsing audit text, so it carries the counts as columns.
type Run struct {
	ID         string `json:"id"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	UserID     string `json:"userId,omitempty"`
	User       string `json:"user"`
	Mode       string `json:"mode"`
	Prune      bool   `json:"prune"`
	Created    int    `json:"created"`
	Changed    int    `json:"changed"`
	Deleted    int    `json:"deleted"`
	Skipped    int    `json:"skipped"`
	Failed     int    `json:"failed"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
}

// RunPage is one page of runs, newest first.
type RunPage struct {
	Items []Run `json:"items"`
	Total int   `json:"total"`
}

// RunQuery filters and pages ListRuns. Mode and Status are optional.
type RunQuery struct {
	Mode, Status, From, To string
	Limit, Offset          int
}

// ErrInvalidRunRange is returned for a from or to that is not RFC 3339.
var ErrInvalidRunRange = errors.New("configsync: from and to must be RFC 3339 timestamps")

// RunStore persists and lists runs. A nil store records nothing, so a service
// built without a database (the kind tests) still applies.
type RunStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewRunStore returns a store over db.
func NewRunStore(db *sql.DB) *RunStore {
	return &RunStore{db: db, now: time.Now}
}

// ApplyRun builds the record of an apply from its result, counting only steps that were applied.
// res is the zero value when the apply failed before any step ran.
func ApplyRun(userID, user string, prune bool, fingerprint string, started, finished time.Time, res ApplyResult, err error) Run {
	run := Run{
		UserID: userID, User: user, Mode: RunModeApply, Prune: prune, Status: RunSuccess,
		StartedAt: started.UTC().Format(time.RFC3339), FinishedAt: finished.UTC().Format(time.RFC3339),
		Skipped: res.Skipped, Failed: res.Failed,
	}
	for _, r := range res.Results {
		if r.Status != StatusApplied {
			continue
		}
		switch r.Action {
		case ActionCreate:
			run.Created++
		case ActionChange:
			run.Changed++
		case ActionDelete:
			run.Deleted++
		}
	}
	switch {
	case errors.Is(err, ErrStalePlan), errors.Is(err, ErrPlanInvalid), errors.Is(err, ErrWideningNotAccepted):
		run.Status, run.Error = RunRefused, err.Error()
	case err != nil:
		run.Status, run.Error = RunError, redact.ErrorDetail(err.Error())
	case res.Failed > 0:
		run.Status = RunFailed
		for _, r := range res.Results {
			if r.Status == StatusFailed && r.Error != "" {
				run.Error = r.Error
				break
			}
		}
	}
	return run
}

// Record stores run and returns its id. It fails soft by design at the caller: a
// lost history row must never undo an apply that already changed configuration.
func (s *RunStore) Record(ctx context.Context, run Run) (string, error) {
	if s == nil || s.db == nil {
		return "", nil
	}
	id := xid.New().String()
	stamp := s.now().UTC().Format(time.RFC3339)
	mode := run.Mode
	if mode == "" {
		mode = RunModeApply
	}
	prune := 0
	if run.Prune {
		prune = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO config_sync_runs
		(id, started_at, finished_at, user_id, user_name, mode, prune, created_count, changed_count, deleted_count,
		 skipped_count, failed_count, status, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, run.StartedAt, run.FinishedAt, run.UserID, run.User, mode, prune, run.Created, run.Changed, run.Deleted,
		run.Skipped, run.Failed, run.Status, run.Error, stamp, stamp)
	if err != nil {
		return "", fmt.Errorf("recording config sync run: %w", err)
	}
	return id, nil
}

func normalizeRunTime(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", ErrInvalidRunRange
	}
	return t.UTC().Format(time.RFC3339), nil
}

// ParseRunRange validates the from and to filters of a runs query.
func ParseRunRange(from, to string) (string, string, error) {
	f, err := normalizeRunTime(from)
	if err != nil {
		return "", "", err
	}
	t, err := normalizeRunTime(to)
	if err != nil {
		return "", "", err
	}
	return f, t, nil
}

const (
	runSelect = `SELECT id, started_at, finished_at, user_id, user_name, mode, prune, created_count,
		changed_count, deleted_count, skipped_count, failed_count, status, error FROM config_sync_runs `
	runOrder = ` ORDER BY started_at DESC, id DESC LIMIT ? OFFSET ?`
)

// ListRuns returns runs that started inside [From, To], newest first.
func (s *RunStore) ListRuns(ctx context.Context, q RunQuery) (RunPage, error) {
	page := RunPage{Items: []Run{}}
	if s == nil || s.db == nil {
		return page, nil
	}
	where, args := "WHERE 1 = 1", []any{}
	if q.Mode != "" {
		where += " AND mode = ?"
		args = append(args, q.Mode)
	}
	if q.Status != "" {
		where += " AND status = ?"
		args = append(args, q.Status)
	}
	if q.From != "" {
		where += " AND started_at >= ?"
		args = append(args, q.From)
	}
	if q.To != "" {
		where += " AND started_at <= ?"
		args = append(args, q.To)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM config_sync_runs `+where, args...).Scan(&page.Total); err != nil { // SQL identifier: where is built from literals above
		return page, fmt.Errorf("counting config sync runs: %w", err)
	}
	limit := q.Limit
	if limit <= 0 || limit > 1000 {
		limit = 25
	}
	args = append(args, limit, max(q.Offset, 0))
	query := runSelect + where + runOrder // SQL identifier: where is built from literals above
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return page, fmt.Errorf("listing config sync runs: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	for rows.Next() {
		var r Run
		var prune int
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.FinishedAt, &r.UserID, &r.User, &r.Mode, &prune, &r.Created,
			&r.Changed, &r.Deleted, &r.Skipped, &r.Failed, &r.Status, &r.Error); err != nil {
			return page, fmt.Errorf("scanning config sync run: %w", err)
		}
		r.Prune = prune != 0
		page.Items = append(page.Items, r)
	}
	return page, rows.Err()
}
