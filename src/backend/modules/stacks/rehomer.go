// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// rehomer is the stacks.Rehomer an environment migration moves managed stacks through.
type rehomer struct{ svc *Service }

// NewRehomer returns the Rehomer over svc.
func NewRehomer(svc *Service) stacksc.Rehomer { return rehomer{svc: svc} }

// MigratableStacks lists the managed stacks recorded in envID.
func (r rehomer) MigratableStacks(ctx context.Context, envID string) ([]stacksc.MigratableStack, error) {
	rows, err := r.svc.db.QueryContext(ctx, `SELECT id, name, COALESCE(orchestrator, 'compose') FROM stacks
		WHERE environment_id = ? ORDER BY name LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing stacks to migrate: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []stacksc.MigratableStack{}
	for rows.Next() {
		st := stacksc.MigratableStack{EnvironmentID: envID}
		if err := rows.Scan(&st.ID, &st.Name, &st.Orchestrator); err != nil {
			return nil, fmt.Errorf("reading a stack to migrate: %w", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing stacks to migrate: %w", err)
	}
	return out, nil
}

// Stop runs compose stop, which keeps the containers so a rollback starts them again.
func (r rehomer) Stop(ctx context.Context, ref stacksc.Ref) error {
	st := r.svc.managedIn(ctx, ref.Name, ref.EnvironmentID)
	if st == nil {
		return stacksc.ErrRehomeMismatch
	}
	res := r.svc.runDockerCompose(ctx, []string{"stop"}, st.ProjectPath, nil, ref.EnvironmentID)
	if !res.Success {
		return fmt.Errorf("compose stop %s: %s", ref.Name, res.Error)
	}
	return nil
}

// Rehome moves the stack record with its stack secrets and secret references in one transaction.
func (r rehomer) Rehome(ctx context.Context, name, from, to string) (err error) {
	if name == "" || from == "" || to == "" || from == to {
		return stacksc.ErrRehomeMismatch
	}
	tx, err := r.svc.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting the rehome: %w", err)
	}
	defer func() {
		if err != nil {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				err = errors.Join(err, rbErr)
			}
		}
	}()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM stacks WHERE name = ? AND environment_id = ?`, name, from).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return stacksc.ErrRehomeMismatch
	}
	if err != nil {
		return fmt.Errorf("reading the stack to rehome: %w", err)
	}
	res, err := tx.ExecContext(ctx, `UPDATE stacks SET environment_id = ?, updated_at = ? WHERE id = ? AND environment_id = ?`,
		to, time.Now().UTC().Format(time.RFC3339), id, from)
	if err != nil {
		return fmt.Errorf("rehoming the stack: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return stacksc.ErrRehomeMismatch
	}
	if err = secrets.RehomeStack(ctx, tx, id, name, from, to); err != nil {
		return err
	}
	// The environment the record left keeps the stale copy until a commit removes it; remembering it
	// lets a restart there be refused. Moving back to an environment forgets it for that one.
	if _, err = tx.ExecContext(ctx, `INSERT INTO stack_rehomed_from (stack_id, environment, rehomed_at) VALUES (?, ?, ?)
		ON CONFLICT (stack_id, environment) DO UPDATE SET rehomed_at = excluded.rehomed_at`,
		id, from, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("recording where the stack moved from: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM stack_rehomed_from WHERE stack_id = ? AND environment = ?`, id, to); err != nil {
		return fmt.Errorf("clearing the stack's return: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("committing the rehome: %w", err)
	}
	return nil
}

// Hold takes the stack for an environment migration twice over: the local deploy hub's busy flag
// (refuses a deploy, scale, sleep or wake already queued here) and a row in stack_migration_holds that
// every node consults, so in peer mode another node refuses them too. The row is keyed on the stack id
// and re-entrant for the same holder, so a run resumed after a restart takes its own hold back.
func (r rehomer) Hold(ctx context.Context, name, holder string) error {
	st, err := r.svc.byName(ctx, name)
	if err != nil {
		return err
	}
	if st == nil {
		return stacksc.ErrRehomeMismatch
	}
	if !r.svc.hub.beginMigration(st.ID) {
		return fmt.Errorf("stack %s: %w", name, stacksc.ErrScaleBusy)
	}
	if _, err := r.svc.db.ExecContext(ctx, `INSERT INTO stack_migration_holds (stack_id, stack_name, holder, held_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (stack_id) DO NOTHING`, st.ID, st.Name, holder, time.Now().UTC().Format(time.RFC3339)); err != nil {
		r.svc.hub.endMigration(st.ID)
		return fmt.Errorf("recording the migration hold on %s: %w", name, err)
	}
	var owner string
	if err := r.svc.db.QueryRowContext(ctx, `SELECT holder FROM stack_migration_holds WHERE stack_id = ?`, st.ID).Scan(&owner); err != nil {
		r.svc.hub.endMigration(st.ID)
		return fmt.Errorf("reading the migration hold on %s: %w", name, err)
	}
	if owner != holder {
		r.svc.hub.endMigration(st.ID)
		return fmt.Errorf("stack %s is held by migration %s: %w", name, owner, stacksc.ErrScaleBusy)
	}
	return nil
}

// Release gives back what Hold took; a hold another migration owns is left alone.
func (r rehomer) Release(ctx context.Context, name, holder string) {
	st, err := r.svc.byName(ctx, name)
	if err != nil || st == nil {
		return
	}
	if _, err := r.svc.db.ExecContext(ctx, `DELETE FROM stack_migration_holds WHERE stack_id = ? AND holder = ?`, st.ID, holder); err != nil {
		slog.Error("stacks: releasing the migration hold failed", "stack", name, "error", err)
	}
	r.svc.hub.endMigration(st.ID)
}

// migrating reports whether an environment migration holds the stack, on this node's hub or, for a
// hold taken on another node, in stack_migration_holds. A failed read counts as held: refusing a
// deploy is recoverable, starting a stale copy mid-copy is not.
func (s *Service) migrating(ctx context.Context, stackID string) bool {
	if s.hub.isMigrating(stackID) {
		return true
	}
	if s.db == nil {
		return false
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM stack_migration_holds WHERE stack_id = ?`, stackID).Scan(&n); err != nil {
		slog.Error("stacks: reading migration holds failed; treating the stack as held", "stack", stackID, "error", err)
		return true
	}
	return n > 0
}

// rehomedFrom reports whether a migration moved the stack's record out of envID, which makes the
// containers of that name still there the stale copy. A failed read counts as moved.
func (s *Service) rehomedFrom(ctx context.Context, stackID, envID string) bool {
	if s.db == nil {
		return false
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM stack_rehomed_from WHERE stack_id = ? AND environment = ?`,
		stackID, envID).Scan(&n); err != nil {
		slog.Error("stacks: reading where the stack moved from failed; treating it as moved", "stack", stackID, "error", err)
		return true
	}
	return n > 0
}

// busyError is a scale, sleep or wake's refusal: ErrScaleBusy, joined with ErrStackMigrating while a
// migration holds the stack, so the caller retries later and the operator learns why.
func (s *Service) busyError(ctx context.Context, stackID string) error {
	if s.migrating(ctx, stackID) {
		return fmt.Errorf("%w: %w", stacksc.ErrStackMigrating, stacksc.ErrScaleBusy)
	}
	return stacksc.ErrScaleBusy
}

// Up runs compose up -d on the stack's recorded environment, which must be ref's. It goes straight
// to compose (secrets are still resolved there) rather than through a deploy, which a held stack refuses.
func (r rehomer) Up(ctx context.Context, ref stacksc.Ref) error {
	st := r.svc.managedIn(ctx, ref.Name, ref.EnvironmentID)
	if st == nil {
		return stacksc.ErrRehomeMismatch
	}
	envVars, err := r.svc.loadEnvVars(ctx, st.ID)
	if err != nil {
		return fmt.Errorf("reading the stack environment: %w", err)
	}
	res := r.svc.runDockerCompose(ctx, []string{"up", "-d"}, st.ProjectPath, envVars, ref.EnvironmentID)
	if !res.Success {
		return fmt.Errorf("compose up %s: %s", ref.Name, res.Error)
	}
	return nil
}
