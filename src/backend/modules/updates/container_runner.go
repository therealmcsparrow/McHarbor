// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/redact"

	scanc "github.com/therealmcsparrow/mcharbor/core/contracts/scan"
)

// TargetEnvironment is an environment a policy can reach.
type TargetEnvironment struct {
	ID   string
	Name string
}

// TargetContainer is a container as the runner sees it. Protected marks
// McHarbor's own containers and the connected agent, which no policy may replace.
type TargetContainer struct {
	ID        string
	Name      string
	Image     string
	Protected bool
}

// ImageCandidate is the registry's answer for a container's current tag.
type ImageCandidate struct {
	CurrentDigest   string
	RemoteDigest    string
	UpdateAvailable bool
}

// UpdateTargets is what the runner needs from the containers and environments
// modules; main.go wires an adapter so neither module imports the other.
type UpdateTargets interface {
	Environments(ctx context.Context) ([]TargetEnvironment, error)
	Containers(ctx context.Context, envID string) ([]TargetContainer, error)
	Candidate(ctx context.Context, envID, containerID string) (ImageCandidate, error)
	// Tags lists the tags of repo from its registry, for the semver strategy.
	Tags(ctx context.Context, repo string) ([]string, error)
	// Resolve returns the registry digest image currently names.
	Resolve(ctx context.Context, envID, image string) (string, error)
	// Apply pulls image (the container's own tag when empty) and, when opts.Recreate is
	// set, replaces the container from it with its configuration otherwise unchanged. A
	// health-gated recreate that fails its wait answers a *RolledBackError.
	Apply(ctx context.Context, envID, containerID, image string, opts ApplyOptions) error
}

// ApplyOptions is how Apply changes a container.
type ApplyOptions struct {
	Recreate bool
	// Health, when set, keeps the old container until the new one passes it.
	Health *HealthCheck
}

// HealthCheck is the wait a recreate makes before it removes the old container.
type HealthCheck struct {
	Timeout time.Duration
	Settle  time.Duration
}

// RolledBackError is an update whose new container failed its health wait. Restored is
// false when the old container could not be brought back, and RestoreError says why.
type RolledBackError struct {
	Outcome      string
	Detail       string
	Restored     bool
	RestoreError string
}

// Error is the health result and, when it failed, the restore's own error.
func (e *RolledBackError) Error() string {
	msg := fmt.Sprintf("the new container failed its health check (%s): %s", e.Outcome, e.Detail)
	if !e.Restored {
		return msg + "; restoring the old container failed: " + e.RestoreError
	}
	return msg + "; the old container was restored"
}

// applyOptions is the Apply a policy asks for: a gated recreate when it rolls back.
func applyOptions(p Policy) ApplyOptions {
	opts := ApplyOptions{Recreate: p.AutoRestart}
	if p.AutoRestart && p.RollbackOnUnhealthy {
		g, err := normalizeGates(p.gates())
		if err != nil {
			g.HealthTimeoutSeconds, g.SettleSeconds = DefaultHealthTimeoutSeconds, DefaultSettleSeconds
		}
		opts.Health = &HealthCheck{
			Timeout: time.Duration(g.HealthTimeoutSeconds) * time.Second,
			Settle:  time.Duration(g.SettleSeconds) * time.Second,
		}
	}
	return opts
}

// targetTimeout is one container's window: the pull and recreate, plus its health wait.
func targetTimeout(opts ApplyOptions) time.Duration {
	if opts.Health == nil {
		return perTargetTimeout
	}
	return perTargetTimeout + opts.Health.Timeout
}

// ImageScanner is the scans module seen through the default scanner.
type ImageScanner = scanc.GateScanner

// auditRecorder is the part of *audit.Logger the runner writes to.
type auditRecorder interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

// HistoryDetail is the structured part of an update history row, kept in the
// detail column; environment and reason also have columns of their own for queries.
type HistoryDetail struct {
	EnvironmentID   string `json:"env,omitempty"`
	EnvironmentName string `json:"envName,omitempty"`
	Reason          string `json:"reason"`
	// Image is the tag the container moves to under the semver strategy; empty
	// when it stays on its own tag.
	Image         string      `json:"image,omitempty"`
	CooldownUntil string      `json:"until,omitempty"`
	Baseline      *VulnCounts `json:"base,omitempty"`
	Candidate     *VulnCounts `json:"cand,omitempty"`
	Error         string      `json:"error,omitempty"`
	Actor         string      `json:"actor,omitempty"`
	Trigger       string      `json:"trigger,omitempty"`
	// Health is how the health wait ended on a rolled-back update.
	Health string `json:"health,omitempty"`
}

// RunResult summarises one policy run.
type RunResult struct {
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

// ErrNothingToApply is an override on a container whose image is already current
// or that no longer exists; ErrNotOverridable is an override on a row that was
// not held back by a gate.
var (
	ErrNothingToApply  = errors.New("the container is already on the newest image or no longer exists")
	ErrNotOverridable  = errors.New("only an update a gate held back can be applied anyway")
	ErrRunnerNotWired  = errors.New("the container update runner is not wired on this server")
	ErrRolledBack      = errors.New("the update was rolled back")
	errHistoryNotFound = errors.New("update history row not found")
)

const (
	runnerWorkers    = 4
	perTargetTimeout = 5 * time.Minute
	leaderName       = "container-update-runner"
)

// ContainerRunner executes update policies on their schedule and on demand.
type ContainerRunner struct {
	db      *sql.DB
	svc     *Service
	targets UpdateTargets
	scanner ImageScanner
	audit   auditRecorder
	logger  *slog.Logger
	leader  func(ctx context.Context) bool
	now     func() time.Time
	trigger *EventTrigger

	mu        sync.Mutex
	running   map[string]bool
	lastFired map[string]string
	wg        sync.WaitGroup
}

// NewContainerRunner builds a runner; scanner and recorder may be nil, and a nil
// scanner makes every scan-gated candidate fail closed.
func NewContainerRunner(db *sql.DB, targets UpdateTargets, scanner ImageScanner, recorder auditRecorder, logger *slog.Logger) *ContainerRunner {
	if logger == nil {
		logger = slog.Default()
	}
	return &ContainerRunner{
		db: db, svc: NewService(db), targets: targets, scanner: scanner, audit: recorder, logger: logger,
		now: func() time.Time { return time.Now().UTC() }, running: map[string]bool{}, lastFired: map[string]string{},
	}
}

// Start ticks once a minute until ctx ends.
func (r *ContainerRunner) Start(ctx context.Context) {
	go func() { // goroutine lifecycle: exits when ctx (the app's background context) is cancelled
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				r.wg.Wait()
				return
			case t := <-ticker.C:
				r.tick(ctx, t.UTC())
			}
		}
	}()
}

// tick starts every enabled policy whose schedule matches this minute, on the
// leader only, and never in demo mode, where pulls would reach real registries.
func (r *ContainerRunner) tick(ctx context.Context, now time.Time) {
	if coredemo.Active() {
		return
	}
	enabled, err := runnerEnabled(ctx, r.db)
	if err != nil {
		r.logger.Warn("container updates: reading the runner switch failed", "error", err)
		return
	}
	if !enabled || (r.leader != nil && !r.leader(ctx)) {
		return
	}
	policies, err := r.svc.enabledPolicies(ctx)
	if err != nil {
		r.logger.Warn("container updates: listing policies failed", "error", err)
		return
	}
	minute := now.Format("200601021504")
	for _, p := range policies {
		if !cronspec.Matches(p.Schedule, now) {
			continue
		}
		r.mu.Lock()
		fired := r.lastFired[p.ID] == minute
		r.lastFired[p.ID] = minute
		r.mu.Unlock()
		if !fired {
			r.StartRun(ctx, p, "schedule")
		}
	}
}

// StartRun runs p in the background and reports false when a run of p is
// already in progress.
func (r *ContainerRunner) StartRun(ctx context.Context, p Policy, trigger string) bool {
	return r.StartScopedRun(ctx, p, trigger, nil)
}

// StartScopedRun is StartRun limited to the containers scope names; a scoped run
// that finds none records nothing, so an unrelated event never touches a
// policy's last-run status.
func (r *ContainerRunner) StartScopedRun(ctx context.Context, p Policy, trigger string, scope *ImageScope) bool {
	r.mu.Lock()
	if r.running[p.ID] {
		r.mu.Unlock()
		return false
	}
	r.running[p.ID] = true
	r.mu.Unlock()
	r.wg.Add(1)
	go func() { // goroutine lifecycle: bounded by perTargetTimeout per container and by ctx
		defer r.wg.Done()
		defer func() {
			r.mu.Lock()
			delete(r.running, p.ID)
			r.mu.Unlock()
		}()
		if _, err := r.runPolicy(ctx, p, trigger, scope); err != nil {
			r.logger.Warn("container updates: policy run failed", "policy", p.ID, "error", err)
		}
	}()
	return true
}

// Wait blocks until every run StartRun began has finished; tests use it.
func (r *ContainerRunner) Wait() { r.wg.Wait() }

type runTarget struct {
	env TargetEnvironment
	ctr TargetContainer
}

// RunPolicy checks every container p matches, applies what passes its gates and
// records one history row per container that had a newer image.
func (r *ContainerRunner) RunPolicy(ctx context.Context, p Policy, trigger string) (RunResult, error) {
	return r.runPolicy(ctx, p, trigger, nil)
}

// runPolicy is RunPolicy over every matching container, or only those in scope.
func (r *ContainerRunner) runPolicy(ctx context.Context, p Policy, trigger string, scope *ImageScope) (RunResult, error) {
	var result RunResult
	gates, err := normalizeGates(p.gates())
	if err != nil {
		return result, err
	}
	targets, err := r.collect(ctx, p, scope)
	if err != nil {
		r.markRun(ctx, p.ID, "failure")
		return result, err
	}
	if scope != nil && len(targets) == 0 {
		return result, nil
	}

	work := make(chan runTarget)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < runnerWorkers; i++ {
		wg.Add(1)
		go func() { // goroutine lifecycle: ends when work is closed below
			defer wg.Done()
			for t := range work {
				status := r.processOne(ctx, p, gates, t, trigger)
				mu.Lock()
				switch status {
				case "success":
					result.Updated++
				case "skipped":
					result.Skipped++
				case "failure":
					result.Failed++
				}
				mu.Unlock()
			}
		}()
	}
	for _, t := range targets { // bounded by the matched containers of active environments
		work <- t
	}
	close(work)
	wg.Wait()

	status := "success"
	if result.Failed > 0 {
		status = "failure"
	}
	r.markRun(ctx, p.ID, status)
	return result, nil
}

// collect lists the containers p matches on every environment; an environment
// that cannot be listed is logged and passed over rather than failing the run.
func (r *ContainerRunner) collect(ctx context.Context, p Policy, scope *ImageScope) ([]runTarget, error) {
	envs, err := r.targets.Environments(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	var out []runTarget
	for _, env := range envs {
		if scope != nil && !scope.allowsEnv(env.ID) {
			continue
		}
		if heldForMaintenance(ctx, env.ID) {
			continue
		}
		ctrs, err := r.targets.Containers(ctx, env.ID)
		if err != nil {
			r.logger.Warn("container updates: listing containers failed", "env", env.ID, "error", err)
			continue
		}
		for _, c := range ctrs {
			if c.Protected || !matchesList(p.ContainerMatch, c.Name) || !matchesImage(p.ImageMatch, c.Image) {
				continue
			}
			if _, _, ok := updatableRef(c.Image); !ok {
				continue
			}
			if scope != nil && !scope.matches(c.Image, p.Strategy) {
				continue
			}
			out = append(out, runTarget{env: env, ctr: c})
		}
	}
	return out, nil
}

// processOne returns "success", "skipped", "failure", or "" when the container
// is already current and nothing was recorded.
func (r *ContainerRunner) processOne(ctx context.Context, p Policy, gates PolicyGates, t runTarget, trigger string) string {
	opts := applyOptions(p)
	ctx, cancel := context.WithTimeout(ctx, targetTimeout(opts))
	defer cancel()
	detail := HistoryDetail{EnvironmentID: t.env.ID, EnvironmentName: t.env.Name, Trigger: trigger}
	plan, err := r.plan(ctx, p, t.env.ID, t.ctr)
	if err != nil {
		detail.Reason, detail.Error = ReasonCheckFailed, redact.ErrorDetail(err.Error())
		r.record(ctx, p.ID, t.ctr.Name, t.ctr.Image, t.ctr.Image, "failure", detail)
		return "failure"
	}
	if plan == nil {
		return ""
	}
	oldRef, newRef := plan.oldRef, plan.newRef
	detail.Image = plan.image
	now := r.now()

	// A digest that already failed its health wait here would fail it again every run. The
	// hold belongs to the rollback setting: with it off the operator has accepted the risk.
	if p.RollbackOnUnhealthy && r.rolledBackBefore(ctx, p.ID, t.ctr.Name, newRef) {
		detail.Reason = ReasonRolledBackPreviously
		r.record(ctx, p.ID, t.ctr.Name, oldRef, newRef, "skipped", detail)
		return "skipped"
	}

	if gates.MinImageAgeHours > 0 {
		firstSeen, err := r.svc.firstSeen(ctx, p.ID, t.ctr.Name, newRef)
		if err != nil {
			r.logger.Warn("container updates: reading first-seen time failed", "policy", p.ID, "error", err)
		}
		if firstSeen.IsZero() {
			firstSeen = now
		}
		if inCooldown(gates, firstSeen, now) {
			detail.Reason = ReasonCooldown
			detail.CooldownUntil = cooldownUntil(gates, firstSeen).Format(time.RFC3339)
			r.record(ctx, p.ID, t.ctr.Name, oldRef, newRef, "skipped", detail)
			return "skipped"
		}
	}

	if gates.ScanGate != ScanGateOff {
		base, candCounts, err := r.scanPair(ctx, t.env.ID, oldRef, newRef)
		if err != nil {
			detail.Reason, detail.Error = ReasonScanFailed, redact.ErrorDetail(err.Error())
			r.record(ctx, p.ID, t.ctr.Name, oldRef, newRef, "skipped", detail)
			return "skipped"
		}
		detail.Baseline, detail.Candidate = &base, &candCounts
		if scanGateRefuses(gates.ScanGate, base, candCounts) {
			detail.Reason = ReasonScanGate
			r.record(ctx, p.ID, t.ctr.Name, oldRef, newRef, "skipped", detail)
			return "skipped"
		}
	}

	if err := r.targets.Apply(ctx, t.env.ID, t.ctr.ID, plan.image, opts); err != nil {
		if r.recordRollback(ctx, p, t.env.ID, t.ctr.Name, oldRef, newRef, detail, err) {
			return "failure"
		}
		detail.Reason, detail.Error = ReasonApplyFailed, redact.ErrorDetail(err.Error())
		r.record(ctx, p.ID, t.ctr.Name, oldRef, newRef, "failure", detail)
		return "failure"
	}
	detail.Reason = ReasonUpdated
	if !p.AutoRestart {
		detail.Reason = ReasonPulled
	}
	r.record(ctx, p.ID, t.ctr.Name, oldRef, newRef, "success", detail)
	r.auditApply(ctx, "system", "system", p, t.env.ID, t.ctr.Name, newRef, "container_update.apply", "info")
	return "success"
}

// rolledBackBefore is the service check, logged and treated as "no" when it cannot be read.
func (r *ContainerRunner) rolledBackBefore(ctx context.Context, policyID, container, newRef string) bool {
	rolledBack, err := r.svc.rolledBackBefore(ctx, policyID, container, newRef)
	if err != nil {
		r.logger.Warn("container updates: reading the last outcome failed", "policy", policyID, "error", err)
	}
	return rolledBack
}

// updatePlan is what a container would move to: oldRef and newRef are digest
// references, image is the new tag when the semver strategy moves it, else "".
type updatePlan struct {
	oldRef, newRef, image string
}

// plan returns nil when the container is current. Under semver a newer tag of the
// same shape and major wins; otherwise a new build of the current tag does.
func (r *ContainerRunner) plan(ctx context.Context, p Policy, envID string, ctr TargetContainer) (*updatePlan, error) {
	repo, tag, ok := updatableRef(ctr.Image)
	if !ok {
		return nil, nil
	}
	cand, err := r.targets.Candidate(ctx, envID, ctr.ID)
	if err != nil {
		return nil, err
	}
	oldRef := ctr.Image
	if cand.CurrentDigest != "" {
		oldRef = candidateRef(repo, cand.CurrentDigest)
	}
	if p.Strategy == StrategySemver {
		tags, err := r.targets.Tags(ctx, repo)
		if err != nil {
			return nil, fmt.Errorf("listing the tags of %s: %w", repo, err)
		}
		if next, ok := nextSemverTag(tag, tags); ok {
			image := repo + ":" + next
			digest, err := r.targets.Resolve(ctx, envID, image)
			if err != nil {
				return nil, fmt.Errorf("resolving %s: %w", image, err)
			}
			return &updatePlan{oldRef: oldRef, newRef: candidateRef(repo, digest), image: image}, nil
		}
	}
	if !cand.UpdateAvailable || cand.RemoteDigest == "" {
		return nil, nil
	}
	return &updatePlan{oldRef: oldRef, newRef: candidateRef(repo, cand.RemoteDigest)}, nil
}

func (r *ContainerRunner) scanPair(ctx context.Context, envID, oldRef, newRef string) (VulnCounts, VulnCounts, error) {
	if r.scanner == nil {
		return VulnCounts{}, VulnCounts{}, errors.New("no image scanner is available")
	}
	base, err := r.scanner.Baseline(ctx, envID, oldRef)
	if err != nil {
		return VulnCounts{}, VulnCounts{}, fmt.Errorf("scanning the running image: %w", err)
	}
	cand, err := r.scanner.Scan(ctx, envID, newRef)
	if err != nil {
		return VulnCounts{}, VulnCounts{}, fmt.Errorf("scanning the new image: %w", err)
	}
	return base, cand, nil
}

// ApplyOverride applies the update a gate held back in history row historyID,
// bypassing every gate, on the operator's explicit request; the handler audits it.
func (r *ContainerRunner) ApplyOverride(ctx context.Context, p Policy, historyID, username string) (*UpdateHistory, error) {
	// A closed tab or a proxy timeout must not cancel the health wait: that would roll back a
	// container that was about to pass. The override gets the same window a scheduled one has.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), targetTimeout(applyOptions(p)))
	defer cancel()
	row, err := r.svc.historyRow(ctx, p.ID, historyID)
	if err != nil {
		return nil, err
	}
	if row.Status != "skipped" || row.Detail == nil || row.Detail.EnvironmentID == "" {
		return nil, ErrNotOverridable
	}
	envID := row.Detail.EnvironmentID
	ctrs, err := r.targets.Containers(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	var target *TargetContainer
	for i := range ctrs {
		if ctrs[i].Name == row.Container && !ctrs[i].Protected {
			target = &ctrs[i]
			break
		}
	}
	if target == nil {
		return nil, ErrNothingToApply
	}
	plan, err := r.plan(ctx, p, envID, *target)
	if err != nil {
		return nil, fmt.Errorf("checking the registry: %w", err)
	}
	if plan == nil {
		return nil, ErrNothingToApply
	}
	oldRef, newRef := plan.oldRef, plan.newRef
	detail := HistoryDetail{
		EnvironmentID: envID, EnvironmentName: row.Detail.EnvironmentName,
		Reason: ReasonOverride, Actor: username, Trigger: "override", Image: plan.image,
	}
	if err := r.targets.Apply(ctx, envID, target.ID, plan.image, applyOptions(p)); err != nil {
		if r.recordRollback(ctx, p, envID, target.Name, oldRef, newRef, detail, err) {
			return nil, fmt.Errorf("%w: %w", ErrRolledBack, err)
		}
		return nil, fmt.Errorf("applying the update: %w", err)
	}
	id := r.record(ctx, p.ID, target.Name, oldRef, newRef, "success", detail)
	return r.svc.historyRow(ctx, p.ID, id)
}

// record inserts one history row and returns its ID.
func (r *ContainerRunner) record(ctx context.Context, policyID, container, oldRef, newRef, status string, d HistoryDetail) string {
	id := xid.New().String()
	payload, err := json.Marshal(d)
	if err != nil {
		r.logger.Warn("container updates: encoding history detail failed", "error", err)
		payload = []byte(`{}`)
	}
	now := r.now().Format(time.RFC3339)
	if _, err := r.db.ExecContext(context.WithoutCancel(ctx),
		`INSERT INTO update_history (id, policy_id, container, old_image, new_image, status, message,
		 environment_id, reason, detail, executed_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, policyID, container, oldRef, newRef, status, d.Error,
		d.EnvironmentID, d.Reason, string(payload), now, now, now); err != nil {
		r.logger.Warn("container updates: writing history failed", "policy", policyID, "error", err)
	}
	return id
}

func (r *ContainerRunner) markRun(ctx context.Context, policyID, status string) {
	now := r.now().Format(time.RFC3339)
	if _, err := r.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE update_policies SET last_run_at = ?, last_run_status = ?, updated_at = ? WHERE id = ?`,
		now, status, now, policyID); err != nil {
		r.logger.Warn("container updates: recording the run failed", "policy", policyID, "error", err)
	}
}

func (r *ContainerRunner) auditApply(ctx context.Context, userID, username string, p Policy, envID, container, newRef, action, severity string) {
	r.auditEvent(ctx, userID, username, p, envID, container, action, severity,
		fmt.Sprintf("policy %s (%s) moved %s to %s", p.Name, p.ID, container, newRef))
}

func (r *ContainerRunner) auditEvent(ctx context.Context, userID, username string, p Policy, envID, container, action, severity, details string) {
	if r.audit == nil {
		return
	}
	if err := r.audit.RecordContext(context.WithoutCancel(ctx), userID, username, audit.Entry{
		Action: action, Severity: severity, EntityType: "container", EntityName: container,
		Details: details, EnvironmentID: envID,
	}); err != nil {
		r.logger.Warn("container updates: audit failed", "policy", p.ID, "error", err)
	}
}

// recordRollback records and audits an update whose new container failed its health
// wait, and reports whether err was one. A restore that failed too is a failure, not a
// rollback: the container may be down, and the audit says so at critical.
func (r *ContainerRunner) recordRollback(ctx context.Context, p Policy, envID, container, oldRef, newRef string, detail HistoryDetail, err error) bool {
	var rb *RolledBackError
	if !errors.As(err, &rb) {
		return false
	}
	detail.Reason, detail.Health, detail.Error = ReasonHealthFailed, rb.Outcome, redact.ErrorDetail(rb.Error())
	status, action, severity := "rolled_back", "container_update.rolled_back", "warning"
	if !rb.Restored {
		status, action, severity = "failure", "container_update.rollback_failed", "critical"
	}
	r.record(ctx, p.ID, container, oldRef, newRef, status, detail)
	userID, username := "system", "system"
	if detail.Actor != "" {
		userID, username = "", detail.Actor
	}
	r.auditEvent(ctx, userID, username, p, envID, container, action, severity,
		fmt.Sprintf("policy %s (%s) tried %s on %s, which was running %s: %s", p.Name, p.ID, newRef, container, oldRef, detail.Error))
	return true
}
