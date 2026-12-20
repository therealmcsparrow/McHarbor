// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// A stack deployed by hook or deploy-event workflow runs more than maxAutomatedDeploys times in
// automatedWindow is in a loop (two stacks whose triggers deploy each other never trip the
// same-stack check), and the next such deploy is refused.
const (
	maxAutomatedDeploys = 3
	automatedWindow     = 10 * time.Minute
)

type deployTarget struct {
	StackID       string
	Name          string
	EnvironmentID string
	Action        stacksc.DeployAction
	ComposeHash   string
}

type actionOverrideKey struct{}

// withDeployAction relabels the deploy a nested call performs, so a build's redeploy that goes
// through UpdateManagedStack reports as a webhook redeploy.
func withDeployAction(ctx context.Context, a stacksc.DeployAction) context.Context {
	return context.WithValue(ctx, actionOverrideKey{}, a)
}

type jobKey struct{}

// deployJob is one admitted deploy: its history row is open and, when a before-hook is set, the
// stack's busy flag is held until the hook finishes.
type deployJob struct {
	svc     *Service
	d       stacksc.Deploy
	cfg     DeployHooks
	claimed bool
	started atomic.Bool
	once    sync.Once
	// rec is the run's live output and cancel handle, registered on the hub while it runs.
	rec *deployRun
}

func (j *deployJob) release() {
	if !j.claimed {
		return
	}
	j.once.Do(func() { j.svc.hub.release(j.d.StackID) })
}

func jobFrom(ctx context.Context) *deployJob {
	j, _ := ctx.Value(jobKey{}).(*deployJob)
	return j
}

// PreparedDeploy is a deploy admitted ahead of its run, so the caller can answer 202 with the
// history id while the before-hook and the deploy run in the background.
type PreparedDeploy struct{ job *deployJob }

// ID is the deploy's history id.
func (p *PreparedDeploy) ID() string { return p.job.d.DeployID }

// Context returns ctx carrying the prepared deploy, so the deploy action called with it runs this one.
func (p *PreparedDeploy) Context(ctx context.Context) context.Context {
	return context.WithValue(ctx, jobKey{}, p.job)
}

// Abandon closes a prepared deploy whose action never reached the deploy, releasing the stack.
func (p *PreparedDeploy) Abandon(ctx context.Context) { p.job.abandon(ctx) }

func refusalResult(ref *HookRefusal) *ComposeResult {
	return &ComposeResult{Success: false, Error: ref.Error(), HookRefusal: ref}
}

// BeginAsyncDeploy admits a deploy of the managed stack name in envID when it has a before-deploy
// hook, which can outlast the request that asked for the deploy. It returns nil, nil, nil when
// there is nothing to wait for and the caller deploys in the request as before.
func (s *Service) BeginAsyncDeploy(ctx context.Context, name, envID string, action stacksc.DeployAction) (*PreparedDeploy, *HookRefusal, error) {
	st := s.managedIn(ctx, name, envID)
	if st == nil || s.hub.Runner() == nil || s.loadHooks(ctx, st.ID).BeforeWorkflowID == "" {
		return nil, nil, nil
	}
	stackEnv := ""
	if st.EnvironmentID != nil {
		stackEnv = *st.EnvironmentID
	}
	job, ref := s.prepareDeploy(ctx, s.targetOf(st, stackEnv, action))
	if ref != nil {
		return nil, ref, nil
	}
	return &PreparedDeploy{job: job}, nil, nil
}

// prepareDeploy decides whether a deploy may start: not from inside its own stack's hook, not
// past the automated-deploy cap, and not while another deploy waits on the stack's hook. On
// success its history row is open.
func (s *Service) prepareDeploy(ctx context.Context, tgt deployTarget) (*deployJob, *HookRefusal) {
	action := tgt.Action
	if o, ok := ctx.Value(actionOverrideKey{}).(stacksc.DeployAction); ok {
		action = o
	}
	_, actor := actorOf(ctx)
	d := stacksc.Deploy{DeployID: xid.New().String(), StackID: tgt.StackID, StackName: tgt.Name, EnvironmentID: tgt.EnvironmentID,
		Action: action, Actor: actor, ComposeHash: tgt.ComposeHash}
	origin := stacksc.AutomatedOrigin(ctx)

	if stacksc.InHookRun(ctx, tgt.StackID) {
		return nil, s.reject(ctx, d, origin, &HookRefusal{Code: ErrStackDeployHookRecursion, Outcome: "recursion"})
	}
	if origin != "" {
		n, err := s.recentAutomatedDeploys(ctx, tgt.StackID)
		switch {
		case err != nil:
			// A loop guard that cannot count must not wave the deploy through.
			slog.Error("stacks: counting automated deploys failed; refusing the deploy", "stack", tgt.Name, "error", err)
			return nil, s.reject(ctx, d, origin, &HookRefusal{Code: ErrStackDeployLoopCheckFailed, Outcome: "check_failed"})
		case n >= maxAutomatedDeploys:
			return nil, s.reject(ctx, d, origin, &HookRefusal{Code: ErrStackDeployHookRecursion, Outcome: "rate_limited"})
		}
	}
	cfg := s.loadHooks(ctx, tgt.StackID)
	if s.hub.Runner() == nil {
		cfg.BeforeWorkflowID, cfg.AfterWorkflowID = "", ""
	}
	if s.migrating(ctx, tgt.StackID) {
		return nil, s.reject(ctx, d, origin, &HookRefusal{Code: ErrStackMigrating, Outcome: "migrating"})
	}
	job := &deployJob{svc: s, d: d, cfg: cfg}
	status := deployDeploying
	if cfg.BeforeWorkflowID != "" {
		if !s.hub.claim(tgt.StackID) {
			return nil, s.reject(ctx, d, origin, &HookRefusal{Code: ErrStackDeployInProgress, Outcome: "in_progress"})
		}
		job.claimed = true
		status = deployBeforeHook
	}
	s.openDeploy(ctx, d, status, origin)
	job.rec = newDeployRun(d.DeployID, d.StackID, d.StackName, d.EnvironmentID, string(d.Action), status)
	s.hub.addRun(job.rec)
	return job, nil
}

// recentAutomatedDeploys counts the stack's deploys inside the window that a hook or deploy-event
// workflow started and that were not refused.
func (s *Service) recentAutomatedDeploys(ctx context.Context, stackID string) (int, error) {
	since := time.Now().Add(-automatedWindow).UTC().Format(time.RFC3339)
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM stack_deploys WHERE stack_id = ? AND origin <> '' AND status <> ? AND started_at >= ?`,
		stackID, deployRefused, since,
	).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting the stack's automated deploys: %w", err)
	}
	return n, nil
}

// reject records a deploy that was refused before it started.
func (s *Service) reject(ctx context.Context, d stacksc.Deploy, origin string, ref *HookRefusal) *HookRefusal {
	s.openDeploy(ctx, d, deployRefused, origin)
	s.finishRefused(ctx, d, ref)
	return ref
}

// runDeploy brackets one deploy, run, with the stack's before-hook, the deploy events, the history
// row and the after-hook. A deploy started from inside the hook of the same stack is refused.
func (s *Service) runDeploy(ctx context.Context, tgt deployTarget, run func(context.Context) *ComposeResult) *ComposeResult {
	job := jobFrom(ctx)
	if job == nil || job.d.StackID != tgt.StackID {
		var ref *HookRefusal
		if job, ref = s.prepareDeploy(ctx, tgt); ref != nil {
			return refusalResult(ref)
		}
	}
	return job.run(ctx, run)
}

// run brackets the deploy with its live output and cancel handle: the run's context ends when
// someone cancels it, and its output stays readable after it finished.
func (j *deployJob) run(ctx context.Context, run func(context.Context) *ComposeResult) (res *ComposeResult) {
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	j.rec.attach(cancel)
	defer func() { j.rec.finish(runOutcome(res)) }()
	return j.runInner(withDeployRun(runCtx, j.rec), run)
}

// runOutcome is the history status a finished run reports to its viewers.
func runOutcome(res *ComposeResult) string {
	switch {
	case res == nil:
		return deployFailed
	case res.Success:
		return deploySucceeded
	case res.HookRefusal != nil && res.HookRefusal.Code == ErrStackDeployCancelled:
		return deployCancelled
	case res.HookRefusal != nil:
		return deployRefused
	}
	return deployFailed
}

// cancelled reports whether someone cancelled the run.
func (j *deployJob) cancelled() bool {
	c, _ := j.rec.isCancelled()
	return c
}

// finishCancelled ends the job as a cancelled deploy: its own status, the failed event and the
// after-hook as for a failure, and a refusal the handlers answer with 409 and the code.
func (j *deployJob) finishCancelled(ctx context.Context) *ComposeResult {
	ctx = context.WithoutCancel(ctx)
	_, by := j.rec.isCancelled()
	d := j.d
	d.ErrorCode = string(ErrStackDeployCancelled)
	detail := "cancelled by " + by
	j.svc.setDeployStatus(ctx, d.DeployID, deployCancelled, d.ErrorCode, detail)
	j.rec.note("deploy cancelled")
	hooks.Publish(j.svc.hub.Bus(), stacksc.DeployFailedEvent, d)
	j.svc.runAfterHook(ctx, d, j.cfg, false)
	ref := &HookRefusal{Code: ErrStackDeployCancelled, Outcome: "cancelled", Detail: detail}
	return &ComposeResult{Success: false, Error: ref.Error(), HookRefusal: ref}
}

func (j *deployJob) runInner(ctx context.Context, run func(context.Context) *ComposeResult) *ComposeResult {
	j.started.Store(true)
	s, d := j.svc, j.d
	// A deploy a hook workflow starts must not pick this job up from the context it inherits.
	ctx = context.WithValue(ctx, jobKey{}, (*deployJob)(nil))
	defer j.release()
	// A scale of the same stack is exclusive: the deploy is refused rather than run beside it.
	if !s.hub.beginDeploy(d.StackID) {
		ref := &HookRefusal{Code: ErrStackDeployInProgress, Outcome: "in_progress"}
		if s.migrating(ctx, d.StackID) {
			ref = &HookRefusal{Code: ErrStackMigrating, Outcome: "migrating"}
		}
		s.finishRefused(ctx, d, ref)
		return refusalResult(ref)
	}
	defer s.hub.endDeploy(d.StackID)
	// A hold taken on another node is only in the database; checked after this node counted the deploy.
	if s.migrating(ctx, d.StackID) {
		ref := &HookRefusal{Code: ErrStackMigrating, Outcome: "migrating"}
		s.finishRefused(ctx, d, ref)
		return refusalResult(ref)
	}
	// The history row is written even when ctx has ended, or it would stay in flight for ever.
	store := context.WithoutCancel(ctx)

	if j.cfg.BeforeWorkflowID != "" {
		ref := s.runBeforeHook(ctx, d, j.cfg)
		j.release()
		if j.cancelled() {
			return j.finishCancelled(ctx)
		}
		if ref != nil {
			s.finishRefused(ctx, d, ref)
			return refusalResult(ref)
		}
		s.setDeployStatus(store, d.DeployID, deployDeploying, "", "")
		j.rec.setStatus(deployDeploying)
	}
	// A deploy whose context ended while the hook ran (shutdown) must not start compose, in warn mode too.
	if err := ctx.Err(); err != nil {
		if j.cancelled() {
			return j.finishCancelled(ctx)
		}
		return j.fail(ctx, fmt.Sprintf("the deploy was cancelled before compose ran: %v", err))
	}
	hooks.Publish(s.hub.Bus(), stacksc.DeployStartedEvent, d)

	res := run(ctx)
	if res == nil {
		res = &ComposeResult{Error: "the deploy returned no result"}
	}
	// A cancel that came after compose had already succeeded leaves the success standing.
	if !res.Success && j.cancelled() {
		return j.finishCancelled(ctx)
	}
	if res.Success {
		s.setDeployStatus(store, d.DeployID, deploySucceeded, "", "")
		hooks.Publish(s.hub.Bus(), stacksc.DeployedEvent, d)
		s.runAfterHook(ctx, d, j.cfg, true)
		return res
	}
	j.failWith(ctx, res.Error)
	return res
}

// fail ends the job as a failed deploy that never ran compose.
func (j *deployJob) fail(ctx context.Context, detail string) *ComposeResult {
	j.failWith(ctx, detail)
	return &ComposeResult{Success: false, Error: detail}
}

func (j *deployJob) failWith(ctx context.Context, detail string) {
	d := j.d
	d.ErrorCode = string(ErrStackDeployFailed)
	j.svc.setDeployStatus(context.WithoutCancel(ctx), d.DeployID, deployFailed, d.ErrorCode, detail)
	hooks.Publish(j.svc.hub.Bus(), stacksc.DeployFailedEvent, d)
	j.svc.runAfterHook(ctx, d, j.cfg, false)
}

// abandon closes a job whose deploy never began, so its row does not stay before_hook for ever.
func (j *deployJob) abandon(ctx context.Context) {
	if j.started.Load() {
		return
	}
	j.release()
	j.rec.finish(deployFailed)
	ctx = context.WithoutCancel(ctx)
	j.svc.setDeployStatus(ctx, j.d.DeployID, deployFailed, string(ErrStackDeployFailed), "the deploy did not start")
	d := j.d
	d.ErrorCode = string(ErrStackDeployFailed)
	hooks.Publish(j.svc.hub.Bus(), stacksc.DeployFailedEvent, d)
}

// finishRefused records a refused deploy, tells the bus and audits it.
func (s *Service) finishRefused(ctx context.Context, d stacksc.Deploy, ref *HookRefusal) {
	ctx = context.WithoutCancel(ctx)
	d.ErrorCode = string(ref.Code)
	s.setDeployStatus(ctx, d.DeployID, deployRefused, d.ErrorCode, ref.Error())
	hooks.Publish(s.hub.Bus(), stacksc.DeployFailedEvent, d)
	if a := s.hub.Auditor(); a != nil {
		userID, username := actorOf(ctx)
		a.LogWithUser(nil, userID, username, audit.Entry{
			Action: "stack.deploy_refused_by_hook", EntityType: "stack", EntityID: d.StackID, EntityName: d.StackName,
			EnvironmentID: d.EnvironmentID, Severity: "warning",
			Details: fmt.Sprintf("action=%s outcome=%s workflow=%s run=%s", d.Action, ref.Outcome, ref.WorkflowID, ref.RunID),
		})
	}
	slog.Warn("stacks: deploy refused", "stack", d.StackName, "outcome", ref.Outcome, "workflow", ref.WorkflowID, "run", ref.RunID)
}

// hookInput is the message a hook workflow starts with: the deploy, and which hook this is.
func hookInput(phase string, d stacksc.Deploy, hook string) map[string]any {
	in := d.Payload(phase)
	in["hook"] = hook
	return in
}

// runBeforeHook runs the before-hook and returns a refusal, or nil when the deploy may go ahead.
func (s *Service) runBeforeHook(ctx context.Context, d stacksc.Deploy, cfg DeployHooks) *HookRefusal {
	r := s.hub.Runner()
	if r == nil {
		// The hub lost its runner between admission and the hook; the hook cannot have run.
		return &HookRefusal{Code: ErrStackDeployRefusedByHook, Outcome: "error", WorkflowID: cfg.BeforeWorkflowID}
	}
	timeout := time.Duration(cfg.BeforeTimeoutSeconds) * time.Second
	hookCtx := stacksc.WithAutomated(stacksc.WithHookRun(ctx, d.StackID), stacksc.OriginHook)
	res, err := r.RunAndWait(hookCtx, cfg.BeforeWorkflowID, hookInput("started", d, "before"), timeout)
	outcome := "ok"
	switch {
	case err != nil:
		outcome = "error"
		slog.Error("stacks: running the before-deploy hook failed", "stack", d.StackName, "workflow", cfg.BeforeWorkflowID, "error", err)
		res = wfc.RunResult{WorkflowID: cfg.BeforeWorkflowID, WorkflowName: workflowName(ctx, r, cfg.BeforeWorkflowID)}
	case res.Status == wfc.StatusTimedOut:
		outcome = "timeout"
	case res.Status != wfc.StatusCompleted:
		outcome = "failed"
	}
	s.recordBefore(context.WithoutCancel(ctx), d.DeployID, res, outcome)
	if outcome == "ok" || cfg.BeforeOnFailure == OnFailureWarn {
		if outcome != "ok" {
			slog.Warn("stacks: the before-deploy hook failed; continuing in warn mode", "stack", d.StackName, "outcome", outcome, "run", res.RunID)
		}
		return nil
	}
	return &HookRefusal{Code: ErrStackDeployRefusedByHook, Outcome: outcome, WorkflowID: res.WorkflowID, WorkflowName: res.WorkflowName, RunID: res.RunID, Detail: res.Error}
}

// runAfterHook starts the after-hook when the deploy's outcome matches its condition.
func (s *Service) runAfterHook(ctx context.Context, d stacksc.Deploy, cfg DeployHooks, succeeded bool) {
	r := s.hub.Runner()
	if cfg.AfterWorkflowID == "" || r == nil {
		return
	}
	if (succeeded && cfg.AfterWhen == AfterFailure) || (!succeeded && cfg.AfterWhen == AfterSuccess) {
		return
	}
	phase := "deployed"
	if !succeeded {
		phase = "failed"
	}
	hookCtx := stacksc.WithAutomated(stacksc.WithHookRun(ctx, d.StackID), stacksc.OriginHook)
	res, err := r.Start(hookCtx, cfg.AfterWorkflowID, hookInput(phase, d, "after"))
	if err != nil {
		slog.Error("stacks: starting the after-deploy hook failed", "stack", d.StackName, "workflow", cfg.AfterWorkflowID, "error", err)
		return
	}
	s.recordAfter(context.WithoutCancel(ctx), d.DeployID, res)
}
