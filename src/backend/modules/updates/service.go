// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package updates checks for McHarbor releases and drives self-update and agent update sweeps.
package updates

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Service handles update policy business logic and database operations.
type Service struct {
	db *sql.DB
}

// NewService creates a new updates service.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// policyColumns is the SELECT list scanPolicy reads, in its order.
const policyColumns = `id, name, container_match, image_match, schedule, strategy, auto_restart,
	enabled, last_run_at, last_run_status, created_at, updated_at, min_image_age_hours, scan_gate,
	rollback_on_unhealthy, health_timeout_seconds, settle_seconds`

// historyColumns is the SELECT list scanHistory reads, in its order.
const historyColumns = `id, policy_id, container, old_image, new_image, status, message, executed_at,
	environment_id, reason, detail`

// List returns a paginated list of update policies and the total count.
func (s *Service) List(ctx context.Context, page, perPage int) ([]Policy, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM update_policies").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting update policies: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+policyColumns+` FROM update_policies ORDER BY name ASC LIMIT ? OFFSET ?`,
		perPage, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("listing update policies: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()

	items := []Policy{}
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning policy row: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating policy rows: %w", err)
	}
	return items, total, nil
}

// ByID returns a single update policy by ID, or nil if not found.
func (s *Service) ByID(ctx context.Context, id string) (*Policy, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+policyColumns+` FROM update_policies WHERE id = ? LIMIT 1`, id)
	if err != nil {
		return nil, fmt.Errorf("getting update policy %s: %w", id, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("getting update policy %s: %w", id, err)
		}
		return nil, nil
	}
	p, err := scanPolicy(rows)
	if err != nil {
		return nil, fmt.Errorf("scanning update policy %s: %w", id, err)
	}
	return &p, nil
}

// Create inserts a new update policy; the input's gates must already be valid.
func (s *Service) Create(ctx context.Context, input CreatePolicyInput) (*Policy, error) {
	if input.Strategy == "" {
		input.Strategy = StrategyLatest
	}
	if input.Schedule == "" {
		input.Schedule = defaultPolicySchedule
	}
	if input.ContainerMatch == "" {
		input.ContainerMatch = "*"
	}
	if input.ImageMatch == "" {
		input.ImageMatch = "*"
	}
	rollback := input.RollbackOnUnhealthy == nil || *input.RollbackOnUnhealthy
	gates, err := normalizeGates(PolicyGates{
		MinImageAgeHours: input.MinImageAgeHours, ScanGate: input.ScanGate,
		HealthTimeoutSeconds: input.HealthTimeoutSeconds, SettleSeconds: input.SettleSeconds,
	})
	if err != nil {
		return nil, err
	}

	id := xid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO update_policies (id, name, container_match, image_match, schedule, strategy,
		 auto_restart, enabled, min_image_age_hours, scan_gate, rollback_on_unhealthy, health_timeout_seconds,
		 settle_seconds, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?)`,
		id, input.Name, input.ContainerMatch, input.ImageMatch, input.Schedule,
		input.Strategy, input.AutoRestart, gates.MinImageAgeHours, gates.ScanGate,
		rollback, gates.HealthTimeoutSeconds, gates.SettleSeconds, now, now,
	); err != nil {
		return nil, fmt.Errorf("inserting update policy: %w", err)
	}

	return &Policy{
		ID: id, Name: input.Name, ContainerMatch: input.ContainerMatch,
		ImageMatch: input.ImageMatch, Schedule: input.Schedule, Strategy: input.Strategy,
		AutoRestart: input.AutoRestart, Enabled: true, CreatedAt: now, UpdatedAt: now,
		MinImageAgeHours: gates.MinImageAgeHours, ScanGate: gates.ScanGate, RollbackOnUnhealthy: rollback,
		HealthTimeoutSeconds: gates.HealthTimeoutSeconds, SettleSeconds: gates.SettleSeconds,
	}, nil
}

// Update applies partial updates to an existing policy. Returns the updated
// policy or nil if the ID was not found.
func (s *Service) Update(ctx context.Context, id string, input UpdatePolicyInput) (*Policy, error) {
	current, err := s.ByID(ctx, id)
	if err != nil || current == nil {
		return nil, err
	}
	next := *current
	if input.Name != nil {
		next.Name = *input.Name
	}
	if input.ContainerMatch != nil {
		next.ContainerMatch = *input.ContainerMatch
	}
	if input.ImageMatch != nil {
		next.ImageMatch = *input.ImageMatch
	}
	if input.Schedule != nil {
		next.Schedule = *input.Schedule
	}
	if input.Strategy != nil {
		next.Strategy = *input.Strategy
	}
	if input.AutoRestart != nil {
		next.AutoRestart = *input.AutoRestart
	}
	if input.Enabled != nil {
		next.Enabled = *input.Enabled
	}
	if input.MinImageAgeHours != nil {
		next.MinImageAgeHours = *input.MinImageAgeHours
	}
	if input.ScanGate != nil {
		next.ScanGate = *input.ScanGate
	}
	if input.RollbackOnUnhealthy != nil {
		next.RollbackOnUnhealthy = *input.RollbackOnUnhealthy
	}
	if input.HealthTimeoutSeconds != nil {
		next.HealthTimeoutSeconds = *input.HealthTimeoutSeconds
	}
	if input.SettleSeconds != nil {
		next.SettleSeconds = *input.SettleSeconds
	}
	gates, err := normalizeGates(next.gates())
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE update_policies SET name = ?, container_match = ?, image_match = ?, schedule = ?, strategy = ?,
		 auto_restart = ?, enabled = ?, min_image_age_hours = ?, scan_gate = ?, rollback_on_unhealthy = ?,
		 health_timeout_seconds = ?, settle_seconds = ?, updated_at = ? WHERE id = ?`,
		next.Name, next.ContainerMatch, next.ImageMatch, next.Schedule, next.Strategy,
		next.AutoRestart, next.Enabled, gates.MinImageAgeHours, gates.ScanGate, next.RollbackOnUnhealthy,
		gates.HealthTimeoutSeconds, gates.SettleSeconds, now, id,
	); err != nil {
		return nil, fmt.Errorf("updating update policy %s: %w", id, err)
	}
	return s.ByID(ctx, id)
}

// Delete removes an update policy by ID and drops it from every update webhook scope in
// the same transaction. Returns true if a row was deleted.
func (s *Service) Delete(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("deleting update policy %s: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // a rollback after commit reports ErrTxDone, which is the success path
	result, err := tx.ExecContext(ctx, "DELETE FROM update_policies WHERE id = ?", id)
	if err != nil {
		return false, fmt.Errorf("deleting update policy %s: %w", id, err)
	}
	deleted := db.RowsAffected(result) > 0
	if deleted {
		if err := rewriteWebhookScope(ctx, tx, scopePolicies, id, "", time.Now().UTC()); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("deleting update policy %s: %w", id, err)
	}
	return deleted, nil
}

// History returns a paginated list of update execution records for a policy.
func (s *Service) History(ctx context.Context, policyID string, page, perPage int) ([]UpdateHistory, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM update_history WHERE policy_id = ?", policyID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting update history for policy %s: %w", policyID, err)
	}

	offset := (page - 1) * perPage
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+historyColumns+` FROM update_history WHERE policy_id = ?
		 ORDER BY executed_at DESC, id DESC LIMIT ? OFFSET ?`,
		policyID, perPage, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("listing update history for policy %s: %w", policyID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()

	items := []UpdateHistory{}
	for rows.Next() {
		uh, err := scanHistory(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning history row: %w", err)
		}
		items = append(items, uh)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating history rows: %w", err)
	}
	return items, total, nil
}

// scanPolicy scans a Policy in policyColumns order.
func scanPolicy(rows *sql.Rows) (Policy, error) {
	var p Policy
	var containerMatch, imageMatch, schedule, strategy, lastRunAt, lastRunStatus, scanGate sql.NullString
	var autoRestart, enabled, rollback sql.NullBool
	var minAge, healthTimeout, settle sql.NullInt64

	if err := rows.Scan(&p.ID, &p.Name, &containerMatch, &imageMatch, &schedule,
		&strategy, &autoRestart, &enabled, &lastRunAt, &lastRunStatus,
		&p.CreatedAt, &p.UpdatedAt, &minAge, &scanGate, &rollback, &healthTimeout, &settle); err != nil {
		return Policy{}, err
	}
	p.RollbackOnUnhealthy = !rollback.Valid || rollback.Bool
	p.HealthTimeoutSeconds, p.SettleSeconds = int(healthTimeout.Int64), int(settle.Int64)
	if p.HealthTimeoutSeconds == 0 {
		p.HealthTimeoutSeconds = DefaultHealthTimeoutSeconds
	}
	if p.SettleSeconds == 0 {
		p.SettleSeconds = DefaultSettleSeconds
	}
	p.ContainerMatch = containerMatch.String
	p.ImageMatch = imageMatch.String
	p.Schedule = schedule.String
	p.Strategy = strategy.String
	p.AutoRestart = autoRestart.Bool
	p.Enabled = enabled.Bool
	p.LastRunAt = lastRunAt.String
	p.LastRunStatus = lastRunStatus.String
	p.MinImageAgeHours = int(minAge.Int64)
	p.ScanGate = scanGate.String
	if p.ScanGate == "" {
		p.ScanGate = ScanGateOff
	}
	return p, nil
}

// scanHistory scans an UpdateHistory in historyColumns order. Rows the runner
// wrote before the detail column existed carry their detail as JSON in message.
func scanHistory(rows *sql.Rows) (UpdateHistory, error) {
	var uh UpdateHistory
	var oldImage, newImage, message, envID, reason, detail sql.NullString

	if err := rows.Scan(&uh.ID, &uh.PolicyID, &uh.Container, &oldImage, &newImage,
		&uh.Status, &message, &uh.ExecutedAt, &envID, &reason, &detail); err != nil {
		return UpdateHistory{}, err
	}
	uh.OldImage = oldImage.String
	uh.NewImage = newImage.String
	uh.Message = message.String
	if d := parseHistoryDetail(detail.String); d != nil {
		uh.Detail = d
	} else if d := parseHistoryDetail(message.String); d != nil {
		uh.Detail = d
		uh.Message = d.Error
	}
	if uh.Detail != nil {
		if uh.Detail.EnvironmentID == "" {
			uh.Detail.EnvironmentID = envID.String
		}
		if uh.Detail.Reason == "" {
			uh.Detail.Reason = reason.String
		}
	}
	return uh, nil
}

// policyExistsQuery backs rbac.PinEnvToResource on /updates/{id}. An update
// policy is a global row that drives updates everywhere, so it resolves to no
// environment and only a global grant may read or change it.
const policyExistsQuery = `SELECT '' FROM update_policies WHERE id = ?`

// PolicyEnvironment reports "" (global) for an existing policy.
func (s *Service) PolicyEnvironment(ctx context.Context, id string) (string, bool, error) {
	return rbac.EnvOfRow(ctx, s.db, policyExistsQuery, id)
}

// errNoRows reports a missing row whatever the driver wraps it in.
func errNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
