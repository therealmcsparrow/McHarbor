// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	wfc "github.com/therealmcsparrow/mcharbor/core/contracts/workflows"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// How a failed before-deploy hook is treated, and when the after-deploy hook runs.
const (
	OnFailureRefuse = "refuse"
	OnFailureWarn   = "warn"
	AfterSuccess    = "success"
	AfterFailure    = "failure"
	AfterAlways     = "always"
)

// Bounds of a before-deploy hook's wait: five minutes unless set, an hour at most.
const (
	DefaultBeforeTimeoutSeconds = 300
	MaxBeforeTimeoutSeconds     = 3600
)

// permWorkflowsRun is the key a hook's workflow runs under: a hook starts it as the system on
// every deploy, so whoever sets one must be allowed to run workflows. It is the workflows
// module's key, named here because modules do not import each other.
const permWorkflowsRun rbac.Permission = "workflows.run"

// Deploy history statuses. A row is before_hook while the hook runs and deploying while compose does;
// cancelled is a deploy someone stopped while it ran.
const (
	deployBeforeHook = "before_hook"
	deployDeploying  = "deploying"
	deploySucceeded  = "succeeded"
	deployFailed     = "failed"
	deployRefused    = "refused"
	deployCancelled  = "cancelled"
)

// ErrHooksInvalid is returned for hook settings that fail validation.
var ErrHooksInvalid = errors.New("stacks: the deploy hook settings are not valid")

// ErrHooksUnavailable is returned when a hook is set while no workflow runner is present.
var ErrHooksUnavailable = errors.New("stacks: deploy hooks need the workflows module")

// ErrHooksForbidden is returned when the caller picks a hook workflow without holding workflows.run.
var ErrHooksForbidden = errors.New("stacks: setting a deploy hook needs the workflows.run permission")

// PermissionChecker answers whether a user holds a permission on an environment; the RBAC service is one.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error)
}

// DeployHooks is a stack's before and after deploy hooks.
type DeployHooks struct {
	BeforeWorkflowID     string `json:"beforeWorkflowId"`
	BeforeTimeoutSeconds int    `json:"beforeTimeoutSeconds"`
	BeforeOnFailure      string `json:"beforeOnFailure"`
	AfterWorkflowID      string `json:"afterWorkflowId"`
	AfterWhen            string `json:"afterWhen"`
}

// DeployHooksView is DeployHooks as the API shows it: the workflow names, and whether this
// instance can run hooks at all.
type DeployHooksView struct {
	DeployHooks
	BeforeWorkflowName string `json:"beforeWorkflowName"`
	AfterWorkflowName  string `json:"afterWorkflowName"`
	Available          bool   `json:"available"`
}

// DeployRecord is one row of a stack's deploy history.
type DeployRecord struct {
	ID          string `json:"id"`
	Action      string `json:"action"`
	Actor       string `json:"actor"`
	Status      string `json:"status"`
	ErrorCode   string `json:"errorCode"`
	ErrorDetail string `json:"errorDetail"`
	// Origin is hook or event for a deploy a hook or deploy-event workflow started, empty otherwise.
	Origin             string `json:"origin"`
	ComposeHash        string `json:"composeHash"`
	BeforeWorkflowID   string `json:"beforeWorkflowId"`
	BeforeWorkflowName string `json:"beforeWorkflowName"`
	BeforeRunID        string `json:"beforeRunId"`
	BeforeOutcome      string `json:"beforeOutcome"`
	// HookWarning is set when the before-hook failed in warn mode and the deploy went ahead.
	HookWarning       bool   `json:"hookWarning"`
	AfterWorkflowID   string `json:"afterWorkflowId"`
	AfterWorkflowName string `json:"afterWorkflowName"`
	AfterRunID        string `json:"afterRunId"`
	StartedAt         string `json:"startedAt"`
	FinishedAt        string `json:"finishedAt"`
	// Detail is the note of a scale: the service, its replica change and why.
	Detail string `json:"detail"`
}

// HookRefusal is why a deploy did not run because of a hook or a loop guard: the before-hook
// failed or timed out in refuse mode, the deploy came from a hook or event workflow too often, or
// another deploy of the stack is already waiting on its hook. It is an error so the paths that
// return one (create, git redeploy) pass it up unchanged.
type HookRefusal struct {
	Code         i18n.MsgCode `json:"code"`
	Outcome      string       `json:"outcome"`
	WorkflowID   string       `json:"workflowId"`
	WorkflowName string       `json:"workflowName"`
	RunID        string       `json:"runId"`
	Detail       string       `json:"detail"`
}

// Error names the workflow and the run, so a caller that only has the error still links them.
func (r *HookRefusal) Error() string {
	switch r.Code {
	case ErrStackDeployHookRecursion:
		return "a hook or deploy-event workflow deployed this stack in a loop, or a hook workflow tried to deploy its own stack"
	case ErrStackDeployInProgress:
		return "a deploy of this stack is already running its before-deploy hook"
	case ErrStackDeployCancelled:
		return "the deploy was cancelled"
	}
	return fmt.Sprintf("deploy refused: the before-deploy hook workflow %q (run %s) %s", r.WorkflowName, r.RunID, r.Outcome)
}

// MsgCode is the i18n code of the refusal, so a consumer that cannot import this module (a
// GitOps promotion, a workflow node) stores the code and renders the message in its own language.
func (r *HookRefusal) MsgCode() string { return string(r.Code) }

// MsgArgs are the arguments of the refusal's message: the hook workflow's name for a refusal by
// the hook, none for a loop guard.
func (r *HookRefusal) MsgArgs() []any {
	if r.Code == ErrStackDeployRefusedByHook {
		return []any{r.WorkflowName}
	}
	return nil
}

// SetPermissionChecker sets how the hook settings check the caller's workflows.run grant, and
// how a saved vault reference checks the saver's secrets.use.
func (s *Service) SetPermissionChecker(c PermissionChecker) {
	s.perms = c
	s.authorizeVault(c)
}

// HooksAvailable reports whether the hub has a workflow runner.
func (s *Service) HooksAvailable() bool { return s.hub.Runner() != nil }

func composeHashOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func actorOf(ctx context.Context) (id, name string) {
	if u := auth.UserFromContext(ctx); u != nil {
		return u.ID, u.Username
	}
	return "", "system"
}

// validate normalises h in place and reports ErrHooksInvalid for anything outside the bounds.
func (h *DeployHooks) validate() error {
	if h.BeforeTimeoutSeconds == 0 {
		h.BeforeTimeoutSeconds = DefaultBeforeTimeoutSeconds
	}
	if h.BeforeOnFailure == "" {
		h.BeforeOnFailure = OnFailureRefuse
	}
	if h.AfterWhen == "" {
		h.AfterWhen = AfterSuccess
	}
	if h.BeforeTimeoutSeconds < 1 || h.BeforeTimeoutSeconds > MaxBeforeTimeoutSeconds {
		return fmt.Errorf("%w: the timeout must be 1 to %d seconds", ErrHooksInvalid, MaxBeforeTimeoutSeconds)
	}
	if h.BeforeOnFailure != OnFailureRefuse && h.BeforeOnFailure != OnFailureWarn {
		return fmt.Errorf("%w: unknown failure mode %q", ErrHooksInvalid, h.BeforeOnFailure)
	}
	if h.AfterWhen != AfterSuccess && h.AfterWhen != AfterFailure && h.AfterWhen != AfterAlways {
		return fmt.Errorf("%w: unknown after-hook condition %q", ErrHooksInvalid, h.AfterWhen)
	}
	return nil
}

func (s *Service) loadHooks(ctx context.Context, stackID string) DeployHooks {
	h := DeployHooks{BeforeTimeoutSeconds: DefaultBeforeTimeoutSeconds, BeforeOnFailure: OnFailureRefuse, AfterWhen: AfterSuccess}
	err := s.db.QueryRowContext(ctx,
		`SELECT before_workflow_id, before_timeout_seconds, before_on_failure, after_workflow_id, after_when
		   FROM stack_deploy_hooks WHERE stack_id = ?`, stackID,
	).Scan(&h.BeforeWorkflowID, &h.BeforeTimeoutSeconds, &h.BeforeOnFailure, &h.AfterWorkflowID, &h.AfterWhen)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Error("stacks: reading deploy hooks failed", "stack", stackID, "error", err)
	}
	return h
}

// DeployHooks returns a stack's hooks with the workflow names, or nil for an unknown stack.
func (s *Service) DeployHooks(ctx context.Context, name string) (*DeployHooksView, error) {
	st, err := s.byName(ctx, name)
	if err != nil || st == nil {
		return nil, err
	}
	view := &DeployHooksView{DeployHooks: s.loadHooks(ctx, st.ID), Available: s.HooksAvailable()}
	if r := s.hub.Runner(); r != nil {
		view.BeforeWorkflowName = workflowName(ctx, r, view.BeforeWorkflowID)
		view.AfterWorkflowName = workflowName(ctx, r, view.AfterWorkflowID)
	}
	return view, nil
}

func workflowName(ctx context.Context, r wfc.Runner, id string) string {
	if id == "" {
		return ""
	}
	name, err := r.Describe(ctx, id)
	if err != nil {
		return ""
	}
	return name
}

// SetDeployHooks validates and stores a stack's hooks, and returns nil for an unknown stack. A
// workflow id must name an existing workflow, naming one with no runner present is refused, and
// so is naming one without the workflows.run permission: the hook runs it as the system.
func (s *Service) SetDeployHooks(ctx context.Context, name string, in DeployHooks) (*DeployHooksView, error) {
	st, err := s.byName(ctx, name)
	if err != nil || st == nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	r := s.hub.Runner()
	for _, id := range []string{in.BeforeWorkflowID, in.AfterWorkflowID} {
		if id == "" {
			continue
		}
		if r == nil {
			return nil, ErrHooksUnavailable
		}
		if err := s.requireWorkflowRun(ctx, st); err != nil {
			return nil, err
		}
		if _, err := r.Describe(ctx, id); err != nil {
			if errors.Is(err, wfc.ErrWorkflowNotFound) {
				return nil, fmt.Errorf("%w: the workflow does not exist", ErrHooksInvalid)
			}
			return nil, fmt.Errorf("checking the hook workflow: %w", err)
		}
	}
	userID, _ := actorOf(ctx)
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO stack_deploy_hooks (stack_id, before_workflow_id, before_timeout_seconds, before_on_failure, after_workflow_id, after_when, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(stack_id) DO UPDATE SET before_workflow_id = excluded.before_workflow_id,
		   before_timeout_seconds = excluded.before_timeout_seconds, before_on_failure = excluded.before_on_failure,
		   after_workflow_id = excluded.after_workflow_id, after_when = excluded.after_when,
		   updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		st.ID, in.BeforeWorkflowID, in.BeforeTimeoutSeconds, in.BeforeOnFailure, in.AfterWorkflowID, in.AfterWhen, userID, now,
	); err != nil {
		return nil, fmt.Errorf("saving the deploy hooks: %w", err)
	}
	return s.DeployHooks(ctx, name)
}

// requireWorkflowRun fails closed with ErrHooksForbidden unless the caller in ctx holds
// workflows.run on the stack's environment; the route gate says the same, this is the service's own check.
func (s *Service) requireWorkflowRun(ctx context.Context, st *Stack) error {
	u := auth.UserFromContext(ctx)
	if u == nil || s.perms == nil {
		return ErrHooksForbidden
	}
	envID := ""
	if st.EnvironmentID != nil {
		envID = *st.EnvironmentID
	}
	ok, err := s.perms.HasPermission(ctx, u.ID, envID, permWorkflowsRun)
	if err != nil {
		return fmt.Errorf("checking workflows.run: %w", err)
	}
	if !ok {
		return ErrHooksForbidden
	}
	return nil
}

// DeployHistory returns a stack's latest deploys, newest first, or nil for an unknown stack.
func (s *Service) DeployHistory(ctx context.Context, name string, limit int) ([]DeployRecord, error) {
	st, err := s.byName(ctx, name)
	if err != nil || st == nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, action, actor, status, error_code, error_detail, origin, compose_hash, before_workflow_id, before_workflow_name, before_run_id,
		        before_outcome, after_workflow_id, after_workflow_name, after_run_id, started_at, finished_at, detail
		   FROM stack_deploys WHERE stack_id = ? ORDER BY started_at DESC, id DESC LIMIT ?`, st.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("reading the deploy history: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []DeployRecord{}
	for rows.Next() {
		var r DeployRecord
		if err := rows.Scan(&r.ID, &r.Action, &r.Actor, &r.Status, &r.ErrorCode, &r.ErrorDetail, &r.Origin, &r.ComposeHash, &r.BeforeWorkflowID, &r.BeforeWorkflowName,
			&r.BeforeRunID, &r.BeforeOutcome, &r.AfterWorkflowID, &r.AfterWorkflowName, &r.AfterRunID, &r.StartedAt, &r.FinishedAt, &r.Detail); err != nil {
			return nil, fmt.Errorf("reading a deploy record: %w", err)
		}
		r.HookWarning = r.BeforeOutcome != "" && r.BeforeOutcome != "ok" && r.Status != deployRefused
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) openDeploy(ctx context.Context, d stacksc.Deploy, status, origin string) {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO stack_deploys (id, stack_id, stack_name, environment_id, action, actor, compose_hash, status, origin, started_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.DeployID, d.StackID, d.StackName, d.EnvironmentID, string(d.Action), d.Actor, d.ComposeHash, status, origin, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		slog.Error("stacks: recording the deploy failed", "stack", d.StackName, "error", err)
	}
}

// maxDetail bounds the error text a history row keeps; compose output is already scrubbed of secrets.
const maxDetail = 2000

func (s *Service) setDeployStatus(ctx context.Context, id, status, errorCode, detail string) {
	finished := ""
	if status != deployBeforeHook && status != deployDeploying {
		finished = time.Now().UTC().Format(time.RFC3339)
	}
	if len(detail) > maxDetail {
		detail = detail[:maxDetail]
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE stack_deploys SET status = ?, error_code = ?, error_detail = ?, finished_at = ? WHERE id = ?`, status, errorCode, detail, finished, id); err != nil {
		slog.Error("stacks: updating the deploy record failed", "deploy", id, "error", err)
	}
}

func (s *Service) recordBefore(ctx context.Context, id string, res wfc.RunResult, outcome string) {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE stack_deploys SET before_workflow_id = ?, before_workflow_name = ?, before_run_id = ?, before_outcome = ? WHERE id = ?`,
		res.WorkflowID, res.WorkflowName, res.RunID, outcome, id,
	); err != nil {
		slog.Error("stacks: recording the before-hook failed", "deploy", id, "error", err)
	}
}

func (s *Service) recordAfter(ctx context.Context, id string, res wfc.RunResult) {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE stack_deploys SET after_workflow_id = ?, after_workflow_name = ?, after_run_id = ? WHERE id = ?`,
		res.WorkflowID, res.WorkflowName, res.RunID, id,
	); err != nil {
		slog.Error("stacks: recording the after-hook failed", "deploy", id, "error", err)
	}
}
