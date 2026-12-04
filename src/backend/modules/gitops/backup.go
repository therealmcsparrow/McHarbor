// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Run outcomes of one stack-config backup.
const (
	BackupRunSuccess   = "success"
	BackupRunUnchanged = "unchanged"
	BackupRunFailed    = "failed"
)

// Triggers a backup run records.
const (
	BackupTriggerManual    = "manual"
	BackupTriggerScheduled = "scheduled"
)

const (
	// backupMessagePrefix opens every backup commit, so a restore lists only those and
	// never offers an operator's own commit in the same repository as a restore point.
	backupMessagePrefix = "McHarbor stack backup"
	backupStacksDir     = "stacks"
	backupTimeout       = 3 * time.Minute
	maxBackupCommits    = 50
	backupCloneDepth    = 100
	maxBackupFileBytes  = 1 << 20
	maxBackupFiles      = 2000
	maxBackupRunsKept   = 200
	maxBackupNameLength = 100
)

// Backup sentinels, each mapped to one i18n code by the handler.
var (
	ErrBackupUnavailable    = errors.New("gitops: stack configuration backup is not wired on this server")
	ErrBackupInvalid        = errors.New("gitops: the backup plan settings are not valid")
	ErrBackupPlanNotFound   = errors.New("gitops: the backup plan does not exist")
	ErrBackupCommitNotFound = errors.New("gitops: that commit is not in the backup repository")
	ErrBackupRemoteMoved    = errors.New("gitops: the branch moved while the backup was being pushed")
	ErrConfigStalePlan      = errors.New("gitops: the restore plan no longer matches the current state")
	ErrConfigPlanInvalid    = errors.New("gitops: the restore plan contains invalid documents")
	// ErrBackupScopeImmutable means an update tried to move a plan to another environment or widen it.
	ErrBackupScopeImmutable = errors.New("gitops: a backup plan keeps the environment it was created for")
	// ErrBackupEnvNotFound means the environment a plan is scoped to does not exist.
	ErrBackupEnvNotFound = errors.New("gitops: the backup plan's environment does not exist")
	// ErrBackupScopeOwnerLost means the user who scoped a plan no longer holds backups.manage on its environment.
	ErrBackupScopeOwnerLost = errors.New("gitops: the user who scoped this plan no longer holds backups.manage on its environment")
)

var (
	backupPrefixPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	backupSHAPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
)

// ConfigAuthorizer answers whether the caller holds perm on envID ("" is global); the
// handler builds it from the request so API keys and elevations count.
type ConfigAuthorizer func(ctx context.Context, envID, perm string) (bool, error)

// ConfigFile is one configuration document as a path relative to the backup folder.
type ConfigFile struct {
	Name string
	Data []byte
}

// ConfigApplyStep is one applied restore step, handed to the handler for auditing.
type ConfigApplyStep struct {
	Kind          string
	Action        string
	Name          string
	EntityID      string
	EnvironmentID string
	Status        string
}

// ConfigApplyOutcome is the result of applying a restore plan; Result is the
// exporter's own JSON-shaped report, passed through to the client unchanged.
type ConfigApplyOutcome struct {
	Applied int
	Skipped int
	Failed  int
	Result  any
}

// ConfigBackupDeps is everything the stack backup needs from outside the module:
// the config-as-code exporter, planner and applier, and the repository's vault-backed
// credential. main.go wires it through internal/bootstrap so no module is imported here.
type ConfigBackupDeps interface {
	ExportStacks(ctx context.Context, environmentID string) ([]ConfigFile, error)
	PlanConfig(ctx context.Context, files []ConfigFile, prune bool, can ConfigAuthorizer) (any, error)
	ApplyConfig(ctx context.Context, files []ConfigFile, prune bool, fingerprint string, can ConfigAuthorizer, audit func(ConfigApplyStep)) (*ConfigApplyOutcome, error)
	RemoteAccess(ctx context.Context, repoID string) (string, gogitclient.AuthMethod, string, error)
}

// BackupPlan commits the stack configuration of every environment, or of the one it is
// scoped to, to one folder of a repository.
type BackupPlan struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	RepoID string `json:"repoId"`
	// EnvironmentID limits the plan to one environment's stacks and moves its gating to
	// that environment; empty means every environment and global grants.
	EnvironmentID string `json:"environmentId,omitempty"`
	// ScopeOwner is the user whose grant on EnvironmentID a scheduled run re-checks.
	ScopeOwner string `json:"-"`
	Branch     string `json:"branch"`
	PathPrefix string `json:"pathPrefix"`
	Cron       string `json:"cron"`
	Enabled    bool   `json:"enabled"`
	NextRunAt  string `json:"nextRunAt,omitempty"`
	LastRunAt  string `json:"lastRunAt,omitempty"`
	LastStatus string `json:"lastStatus,omitempty"`
	LastCommit string `json:"lastCommit,omitempty"`
	LastError  string `json:"lastError,omitempty"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// BackupPlanInput creates or replaces a backup plan.
type BackupPlanInput struct {
	Name          string `json:"name"`
	RepoID        string `json:"repoId"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Branch        string `json:"branch"`
	PathPrefix    string `json:"pathPrefix"`
	Cron          string `json:"cron"`
	Enabled       *bool  `json:"enabled,omitempty"`
}

// BackupRun is the record of one backup attempt.
type BackupRun struct {
	ID          string `json:"id"`
	PlanID      string `json:"planId"`
	Trigger     string `json:"trigger"`
	Status      string `json:"status"`
	Commit      string `json:"commit,omitempty"`
	Changed     bool   `json:"changed"`
	Stacks      int    `json:"stacks"`
	Error       string `json:"error,omitempty"`
	StartedAt   string `json:"startedAt"`
	CompletedAt string `json:"completedAt,omitempty"`
}

// BackupCommit is one restore point: a commit a backup run made.
type BackupCommit struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Author  string `json:"author"`
	When    string `json:"when"`
}

// AttachConfigBackupDeps wires the backup dependencies; until it is called every
// backup route answers that the feature is unavailable.
func (s *Service) AttachConfigBackupDeps(deps ConfigBackupDeps) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wb.backup = deps
}

func (s *Service) backupDeps() (ConfigBackupDeps, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.wb.backup == nil {
		return nil, ErrBackupUnavailable
	}
	return s.wb.backup, nil
}

// cleanBackupPrefix validates the folder a plan writes under: empty for the repository
// root, otherwise relative plain names. A .git part is refused because a write there
// would rewrite the clone's own config or hooks.
func cleanBackupPrefix(p string) (string, error) {
	p = strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"), "/")
	if p == "" {
		return "", nil
	}
	parts := strings.Split(p, "/")
	if len(parts) > 6 {
		return "", fmt.Errorf("%w: the folder is nested too deeply", ErrBackupInvalid)
	}
	for _, part := range parts {
		if !backupPrefixPart.MatchString(part) || strings.EqualFold(part, ".git") || strings.HasSuffix(part, ".lock") {
			return "", fmt.Errorf("%w: %q is not a valid folder name", ErrBackupInvalid, part)
		}
	}
	return strings.Join(parts, "/"), nil
}

func normalizeBackupInput(in *BackupPlanInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.RepoID = strings.TrimSpace(in.RepoID)
	in.Branch = strings.TrimSpace(in.Branch)
	in.Cron = strings.TrimSpace(in.Cron)
	if in.Branch == "" {
		in.Branch = "main"
	}
	if in.Name == "" || len(in.Name) > maxBackupNameLength || in.RepoID == "" || !validBranchName(in.Branch) {
		return ErrBackupInvalid
	}
	if in.Cron != "" && !cronspec.Valid(in.Cron) {
		return fmt.Errorf("%w: the schedule is not a valid cron expression", ErrBackupInvalid)
	}
	prefix, err := cleanBackupPrefix(in.PathPrefix)
	if err != nil {
		return err
	}
	in.PathPrefix = prefix
	return nil
}

const backupPlanColumns = `id, name, repo_id, branch, path_prefix, cron, enabled, COALESCE(next_run_at, ''),
	COALESCE(last_run_at, ''), last_status, last_commit, last_error, created_at, updated_at, environment_id, scope_owner`

type rowScanner interface{ Scan(dest ...any) error }

func scanBackupPlan(row rowScanner) (*BackupPlan, error) {
	var p BackupPlan
	var enabled int
	if err := row.Scan(&p.ID, &p.Name, &p.RepoID, &p.Branch, &p.PathPrefix, &p.Cron, &enabled, &p.NextRunAt,
		&p.LastRunAt, &p.LastStatus, &p.LastCommit, &p.LastError, &p.CreatedAt, &p.UpdatedAt, &p.EnvironmentID, &p.ScopeOwner); err != nil {
		return nil, err
	}
	p.Enabled = enabled != 0
	return &p, nil
}

// nextBackupRun is when a plan runs next, empty for a manual-only or disabled plan.
func nextBackupRun(cron string, enabled bool, from time.Time) string {
	if cron == "" || !enabled {
		return ""
	}
	return cronspec.Next(cron, from).UTC().Format(time.RFC3339)
}

// ListBackupPlans returns every backup plan, oldest first.
func (s *Service) ListBackupPlans(ctx context.Context) ([]BackupPlan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+backupPlanColumns+` FROM stack_git_backup_plans ORDER BY created_at, id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing backup plans: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Debug("gitops: closing the backup plan rows failed", "error", cerr)
		}
	}()
	plans := []BackupPlan{}
	for rows.Next() {
		p, err := scanBackupPlan(rows)
		if err != nil {
			return nil, fmt.Errorf("gitops: reading a backup plan: %w", err)
		}
		plans = append(plans, *p)
	}
	return plans, rows.Err()
}

// BackupPlanByID returns one plan or ErrBackupPlanNotFound.
func (s *Service) BackupPlanByID(ctx context.Context, id string) (*BackupPlan, error) {
	p, err := scanBackupPlan(s.db.QueryRowContext(ctx, `SELECT `+backupPlanColumns+` FROM stack_git_backup_plans WHERE id = ? LIMIT 1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBackupPlanNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("gitops: reading backup plan %s: %w", id, err)
	}
	return p, nil
}

// SaveBackupPlan creates a plan (id empty) or replaces one, after checking the repository exists.
func (s *Service) SaveBackupPlan(ctx context.Context, id, userID string, in BackupPlanInput) (*BackupPlan, error) {
	if _, err := s.backupDeps(); err != nil {
		return nil, err
	}
	if err := normalizeBackupInput(&in); err != nil {
		return nil, err
	}
	exists, err := s.repoExists(ctx, in.RepoID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrWritebackRepoNotFound
	}
	envID, err := s.resolveBackupScope(ctx, id, strings.TrimSpace(in.EnvironmentID))
	if err != nil {
		return nil, err
	}
	owner := ""
	if envID != "" {
		owner = userID
	}
	enabled := in.Enabled == nil || *in.Enabled
	now := s.writebackNow().UTC()
	next := nextBackupRun(in.Cron, enabled, now)
	stamp := now.Format(time.RFC3339)
	if id == "" {
		id = xid.New().String()
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO stack_git_backup_plans (id, name, repo_id, branch, path_prefix, cron, enabled, next_run_at, created_by, created_at, updated_at, environment_id, scope_owner)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, in.Name, in.RepoID, in.Branch, in.PathPrefix, in.Cron, boolInt(enabled), nullIfEmpty(next), userID, stamp, stamp, envID, owner)
	} else {
		var res sql.Result
		res, err = s.db.ExecContext(ctx,
			`UPDATE stack_git_backup_plans SET name = ?, repo_id = ?, branch = ?, path_prefix = ?, cron = ?, enabled = ?,
			 next_run_at = ?, updated_at = ?, scope_owner = CASE WHEN environment_id = '' THEN '' ELSE ? END WHERE id = ?`,
			in.Name, in.RepoID, in.Branch, in.PathPrefix, in.Cron, boolInt(enabled), nullIfEmpty(next), stamp, userID, id)
		if err == nil && db.RowsAffected(res) == 0 {
			return nil, ErrBackupPlanNotFound
		}
	}
	if err != nil {
		return nil, fmt.Errorf("gitops: saving the backup plan: %w", err)
	}
	return s.BackupPlanByID(ctx, id)
}

// resolveBackupScope returns the environment a saved plan is scoped to. A new plan takes
// the requested one after it is checked to exist; an existing plan keeps its own, and a
// request to change it is refused so an update can never move or widen a scope.
func (s *Service) resolveBackupScope(ctx context.Context, planID, requested string) (string, error) {
	if planID != "" {
		current, err := s.BackupPlanByID(ctx, planID)
		if err != nil {
			return "", err
		}
		if requested != "" && requested != current.EnvironmentID {
			return "", ErrBackupScopeImmutable
		}
		return current.EnvironmentID, nil
	}
	if requested == "" {
		return "", nil
	}
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM environments WHERE id = ? LIMIT 1`, requested).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrBackupEnvNotFound
	}
	if err != nil {
		return "", fmt.Errorf("gitops: checking the backup plan's environment: %w", err)
	}
	return requested, nil
}

// BackupPlanEnvironment reports the environment a plan is scoped to ("" for an unscoped
// one) for the route gates, and whether the plan exists.
func (s *Service) BackupPlanEnvironment(ctx context.Context, planID string) (string, bool, error) {
	return rbac.EnvOfRow(ctx, s.db, `SELECT environment_id FROM stack_git_backup_plans WHERE id = ? LIMIT 1`, planID)
}

// scopedConfigAuthorizer narrows can to the plan's environment: a scoped plan may read and
// restore only into that environment, and never at the global level.
func scopedConfigAuthorizer(envID string, can ConfigAuthorizer) ConfigAuthorizer {
	if envID == "" {
		return can
	}
	return func(ctx context.Context, env, perm string) (bool, error) {
		if env != envID {
			return false, nil
		}
		return can(ctx, env, perm)
	}
}

// OwnerAuthorizer answers whether a user, with no request in hand, holds perm on envID.
type OwnerAuthorizer func(ctx context.Context, userID, envID, perm string) (bool, error)

// AttachBackupOwnerCheck wires the check a scheduled run of a scoped plan makes against the
// user who scoped it; without it such a run is refused rather than run unchecked.
func (s *Service) AttachBackupOwnerCheck(can OwnerAuthorizer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wb.backupOwner = can
}

// checkScopeOwner refuses a scheduled run of a scoped plan once the user who scoped it no
// longer holds backups.manage on its environment, so a removed grant also stops the schedule.
func (s *Service) checkScopeOwner(ctx context.Context, plan *BackupPlan) error {
	if plan.EnvironmentID == "" {
		return nil
	}
	s.mu.RLock()
	can := s.wb.backupOwner
	s.mu.RUnlock()
	if can == nil || plan.ScopeOwner == "" {
		return ErrBackupScopeOwnerLost
	}
	ok, err := can(ctx, plan.ScopeOwner, plan.EnvironmentID, string(rbac.PermBackupsManage))
	if err != nil {
		return fmt.Errorf("gitops: checking the plan owner's grant: %w", err)
	}
	if !ok {
		return ErrBackupScopeOwnerLost
	}
	return nil
}

// DeleteBackupPlan removes a plan and its run history; the repository keeps every commit.
func (s *Service) DeleteBackupPlan(ctx context.Context, id string) (*BackupPlan, error) {
	plan, err := s.BackupPlanByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM stack_git_backup_runs WHERE plan_id = ?`, id); err != nil {
		return nil, fmt.Errorf("gitops: removing the runs of backup plan %s: %w", id, err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM stack_git_backup_plans WHERE id = ?`, id); err != nil {
		return nil, fmt.Errorf("gitops: removing backup plan %s: %w", id, err)
	}
	return plan, nil
}

// ListBackupRuns returns the newest runs of a plan.
func (s *Service) ListBackupRuns(ctx context.Context, planID string) ([]BackupRun, error) {
	if _, err := s.BackupPlanByID(ctx, planID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, plan_id, trigger_kind, status, commit_sha, changed, stack_count, error, started_at, COALESCE(completed_at, '')
		 FROM stack_git_backup_runs WHERE plan_id = ? ORDER BY started_at DESC, id DESC LIMIT 50`, planID)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing backup runs: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Debug("gitops: closing the backup run rows failed", "error", cerr)
		}
	}()
	runs := []BackupRun{}
	for rows.Next() {
		var r BackupRun
		var changed int
		if err := rows.Scan(&r.ID, &r.PlanID, &r.Trigger, &r.Status, &r.Commit, &changed, &r.Stacks, &r.Error, &r.StartedAt, &r.CompletedAt); err != nil {
			return nil, fmt.Errorf("gitops: reading a backup run: %w", err)
		}
		r.Changed = changed != 0
		runs = append(runs, r)
	}
	return runs, rows.Err()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}
