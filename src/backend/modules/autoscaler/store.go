// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Record is a stored policy with the state the loop keeps beside it: who saved it last (the loop
// calls the ingress plugin as that operator), when it last scaled, and what it last decided.
type Record struct {
	ID string `json:"id"`
	Policy
	EnvironmentID string `json:"environmentId"`
	UpdatedBy     string `json:"updatedBy"`
	LastScaledAt  string `json:"lastScaledAt"`
	LastDecision  string `json:"lastDecision"`
	// IngressError is why the proxy could not be told about the replicas, empty when it could.
	IngressError string `json:"ingressError"`
	// IngressNotice is a remark about the proxy that is not a failure, such as that its controller
	// must be upgraded before request rates can be read. A code the screen translates.
	IngressNotice string `json:"ingressNotice"`
	UpdatedAt     string `json:"updatedAt"`
}

// ErrNoPolicy is returned when a stack's service has no stored policy.
var ErrNoPolicy = errors.New("autoscaler: no policy for that service")

// store is the module's data layer.
type store struct{ db *sql.DB }

const recordColumns = `id, stack_name, service, environment_id, enabled, min_replicas, max_replicas, cpu_target, memory_target,
rps_target, scale_up_cooldown_seconds, scale_down_cooldown_seconds, updated_by, last_scaled_at, last_decision, ingress_error, ingress_notice, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanRecord(row rowScanner) (Record, error) {
	var r Record
	var enabled int
	err := row.Scan(&r.ID, &r.StackName, &r.Service, &r.EnvironmentID, &enabled, &r.MinReplicas, &r.MaxReplicas, &r.CPUTarget,
		&r.MemoryTarget, &r.RPSTarget, &r.ScaleUpCooldownSec, &r.ScaleDownCooldownSec, &r.UpdatedBy, &r.LastScaledAt, &r.LastDecision, &r.IngressError, &r.IngressNotice, &r.UpdatedAt)
	r.Enabled = enabled == 1
	return r, err
}

func (s *store) query(ctx context.Context, where string, args ...any) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+recordColumns+` FROM autoscale_policies `+where+` LIMIT 1000`, args...) // SQL identifier: where is one of the fixed clauses below, every value is bound
	if err != nil {
		return nil, fmt.Errorf("reading autoscaling policies: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Record{}
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning an autoscaling policy: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// forStack lists every service policy of one stack.
func (s *store) forStack(ctx context.Context, stack string) ([]Record, error) {
	return s.query(ctx, `WHERE stack_name = ? ORDER BY service`, stack)
}

// enabled lists every policy the loop must look at.
func (s *store) enabled(ctx context.Context) ([]Record, error) {
	return s.query(ctx, `WHERE enabled = 1 ORDER BY stack_name, service`)
}

// get returns one service's policy, or ErrNoPolicy.
func (s *store) get(ctx context.Context, stack, service string) (Record, error) {
	rows, err := s.query(ctx, `WHERE stack_name = ? AND service = ?`, stack, service)
	if err != nil {
		return Record{}, err
	}
	if len(rows) == 0 {
		return Record{}, ErrNoPolicy
	}
	return rows[0], nil
}

// upsert saves a policy, keeping the loop's own state (last scale, last decision) on an update.
func (s *store) upsert(ctx context.Context, p Policy, envID, userID string, at time.Time) error {
	now := at.UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO autoscale_policies (id, stack_name, service, environment_id, enabled, min_replicas, max_replicas,
		cpu_target, memory_target, rps_target, scale_up_cooldown_seconds, scale_down_cooldown_seconds, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(stack_name, service) DO UPDATE SET environment_id = excluded.environment_id, enabled = excluded.enabled,
		  min_replicas = excluded.min_replicas, max_replicas = excluded.max_replicas, cpu_target = excluded.cpu_target,
		  memory_target = excluded.memory_target, rps_target = excluded.rps_target,
		  scale_up_cooldown_seconds = excluded.scale_up_cooldown_seconds, scale_down_cooldown_seconds = excluded.scale_down_cooldown_seconds,
		  updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		xid.New().String(), p.StackName, p.Service, envID, b2i(p.Enabled), p.MinReplicas, p.MaxReplicas, p.CPUTarget, p.MemoryTarget,
		p.RPSTarget, p.ScaleUpCooldownSec, p.ScaleDownCooldownSec, userID, now, now)
	if err != nil {
		return fmt.Errorf("saving the autoscaling policy: %w", err)
	}
	return nil
}

// setScaled records a scale and the decision text that drove it.
func (s *store) setScaled(ctx context.Context, id string, at time.Time, decision string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE autoscale_policies SET last_scaled_at = ?, last_decision = ? WHERE id = ?`,
		at.UTC().Format(time.RFC3339), decision, id)
	if err != nil {
		return fmt.Errorf("recording the scale: %w", err)
	}
	return nil
}

// setDecision records what the loop last decided when it did not scale.
func (s *store) setDecision(ctx context.Context, id, decision string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE autoscale_policies SET last_decision = ? WHERE id = ?`, decision, id)
	if err != nil {
		return fmt.Errorf("recording the decision: %w", err)
	}
	return nil
}

// maxIngressError bounds the text a policy keeps of a failed proxy sync.
const maxIngressError = 500

// setIngressError records why the proxy sync failed, or clears it with an empty string.
func (s *store) setIngressError(ctx context.Context, id, msg string) error {
	if len(msg) > maxIngressError {
		msg = msg[:maxIngressError]
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE autoscale_policies SET ingress_error = ? WHERE id = ?`, msg, id); err != nil {
		return fmt.Errorf("recording the proxy sync error: %w", err)
	}
	return nil
}

// setIngressNotice records a remark about the proxy, or clears it with an empty string.
func (s *store) setIngressNotice(ctx context.Context, id, notice string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE autoscale_policies SET ingress_notice = ? WHERE id = ?`, notice, id); err != nil {
		return fmt.Errorf("recording the proxy notice: %w", err)
	}
	return nil
}

// remove deletes one service's policy.
func (s *store) remove(ctx context.Context, stack, service string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM autoscale_policies WHERE stack_name = ? AND service = ?`, stack, service)
	if err != nil {
		return fmt.Errorf("deleting the autoscaling policy: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrNoPolicy
	}
	return nil
}

// removeStack deletes every policy of a stack that no longer exists.
func (s *store) removeStack(ctx context.Context, stack string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM autoscale_policies WHERE stack_name = ?`, stack); err != nil {
		return fmt.Errorf("deleting the policies of a removed stack: %w", err)
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
