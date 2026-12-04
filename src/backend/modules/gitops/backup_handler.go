// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// AttachConfigBackup wires the stack backup dependencies into svc, the service
// gitops.Mount returned; main calls it after gitops.Mount.
func AttachConfigBackup(app *router.AppDeps, svc *Service, deps ConfigBackupDeps) {
	if svc == nil {
		app.Logger.Warn("gitops: the module is not mounted; stack backup to Git stays unavailable")
		return
	}
	svc.AttachConfigBackupDeps(deps)
	svc.AttachBackupOwnerCheck(backupOwnerCheckFor(app.RBACService.AuthorizeContext))
}

// backupOwnerCheckFor asks the full authorizer as the plan's owner, marked Unattended: a
// scheduled run has no request, so overrides and deny policies bind it and a policy reading
// request.* fails closed instead of being skipped by a role-only lookup.
func backupOwnerCheckFor(authorize func(context.Context, rbac.AuthzRequest) (bool, error)) OwnerAuthorizer {
	return func(ctx context.Context, userID, envID, perm string) (bool, error) {
		if authorize == nil || userID == "" || perm == "" {
			return false, nil
		}
		return authorize(ctx, rbac.AuthzRequest{UserID: userID, Permission: rbac.Permission(perm), EnvironmentID: envID, Unattended: true})
	}
}

// writeBackupError maps a backup failure to its i18n code. The caller has already logged it.
func writeBackupError(w http.ResponseWriter, r *http.Request, err error, fallback i18n.MsgCode) {
	switch {
	case errors.Is(err, ErrBackupUnavailable), errors.Is(err, ErrForgeOffline):
		response.ServiceUnavailableCode(w, r, ErrGitopsBackupUnavailable)
	case errors.Is(err, ErrBackupPlanNotFound):
		response.NotFoundCode(w, r, ErrGitopsBackupNotFound)
	case errors.Is(err, ErrBackupCommitNotFound):
		response.NotFoundCode(w, r, ErrGitopsBackupCommitNotFound)
	case errors.Is(err, ErrWritebackRepoNotFound):
		response.BadRequestCode(w, r, ErrGitopsWritebackRepoNotFound)
	case errors.Is(err, ErrBackupScopeImmutable):
		response.ConflictCode(w, r, ErrGitopsBackupScopeImmutable)
	case errors.Is(err, ErrBackupEnvNotFound):
		response.BadRequestCode(w, r, ErrGitopsBackupEnvNotFound)
	case errors.Is(err, ErrBackupInvalid):
		response.BadRequestCause(w, r, ErrGitopsBackupInvalid, err)
	case errors.Is(err, ErrBackupRemoteMoved):
		response.ConflictCode(w, r, ErrGitopsBackupRemoteMoved)
	case errors.Is(err, ErrConfigStalePlan):
		response.ConflictCode(w, r, ErrGitopsBackupStalePlan)
	case errors.Is(err, ErrConfigPlanInvalid):
		response.BadRequestCode(w, r, ErrGitopsBackupPlanInvalid)
	default:
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// configAuthorizer answers per-kind permission questions as the requesting principal,
// so an API key's narrowed grants and an elevation both count.
func (h *Handler) configAuthorizer(r *http.Request) ConfigAuthorizer {
	return func(_ context.Context, envID, perm string) (bool, error) {
		if perm == "" {
			return false, nil
		}
		return h.app.RBACService.AllowedOn(r, envID, rbac.Permission(perm))
	}
}

// HandleListBackupPlans lists the stack backup plans the caller may view: an unscoped plan
// needs a global grant, a scoped one a grant on its environment.
func (h *Handler) HandleListBackupPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.service.ListBackupPlans(r.Context())
	if err != nil {
		h.app.Logger.Error("gitops: listing backup plans failed", "error", err)
		writeBackupError(w, r, err, ErrGitopsBackupFailed)
		return
	}
	visible := make([]BackupPlan, 0, len(plans))
	for _, p := range plans {
		ok, err := h.app.RBACService.AllowedOn(r, p.EnvironmentID, rbac.PermBackupsView)
		if err != nil {
			h.app.Logger.Error("gitops: checking a backup plan's visibility failed", "error", err, "plan", p.ID)
			writeBackupError(w, r, err, ErrGitopsBackupFailed)
			return
		}
		if ok {
			visible = append(visible, p)
		}
	}
	response.OK(w, visible)
}

// planEnvironment is the route gates' resolver: the environment the addressed plan is scoped to.
func (h *Handler) planEnvironment(r *http.Request) (string, bool, error) {
	envID, found, err := h.service.BackupPlanEnvironment(r.Context(), chi.URLParam(r, "planId"))
	if err != nil {
		h.app.Logger.Error("gitops: resolving a backup plan's environment failed", "error", err)
	}
	return envID, found, err
}

func (h *Handler) saveBackupPlan(w http.ResponseWriter, r *http.Request, id, action string) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in BackupPlanInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if id == "" {
		// The route gate only saw ?env=; the plan's own scope decides what it takes.
		ok, err := h.app.RBACService.AllowedOn(r, strings.TrimSpace(in.EnvironmentID), rbac.PermBackupsManage)
		if err != nil {
			h.app.Logger.Error("gitops: checking the backup plan scope grant failed", "error", err)
			writeBackupError(w, r, err, ErrGitopsBackupSaveFailed)
			return
		}
		if !ok {
			response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
			return
		}
	}
	plan, err := h.service.SaveBackupPlan(r.Context(), id, user.ID, in)
	if err != nil {
		h.app.Logger.Error("gitops: saving a backup plan failed", "error", err)
		writeBackupError(w, r, err, ErrGitopsBackupSaveFailed)
		return
	}
	h.audit(r, user, audit.Entry{
		Action: action, Severity: "info", EntityType: "stack_git_backup", EntityID: plan.ID, EntityName: plan.Name,
		EnvironmentID: plan.EnvironmentID,
		Details:       "repo=" + plan.RepoID + " branch=" + plan.Branch + " cron=" + plan.Cron + " environment=" + plan.EnvironmentID,
	})
	response.OK(w, plan)
}

// HandleCreateBackupPlan creates a backup plan.
func (h *Handler) HandleCreateBackupPlan(w http.ResponseWriter, r *http.Request) {
	h.saveBackupPlan(w, r, "", "gitops.stack_backup.created")
}

// HandleUpdateBackupPlan replaces a backup plan.
func (h *Handler) HandleUpdateBackupPlan(w http.ResponseWriter, r *http.Request) {
	h.saveBackupPlan(w, r, chi.URLParam(r, "planId"), "gitops.stack_backup.updated")
}

// HandleDeleteBackupPlan removes a backup plan; the repository keeps its commits.
func (h *Handler) HandleDeleteBackupPlan(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	plan, err := h.service.DeleteBackupPlan(r.Context(), chi.URLParam(r, "planId"))
	if err != nil {
		h.app.Logger.Error("gitops: deleting a backup plan failed", "error", err)
		writeBackupError(w, r, err, ErrGitopsBackupSaveFailed)
		return
	}
	h.audit(r, user, audit.Entry{
		Action: "gitops.stack_backup.deleted", Severity: "warning", EntityType: "stack_git_backup", EntityID: plan.ID, EntityName: plan.Name,
	})
	response.NoContent(w)
}

// HandleRunBackupPlan runs a plan now. The run is recorded even when it fails.
func (h *Handler) HandleRunBackupPlan(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	id := chi.URLParam(r, "planId")
	run, err := h.service.RunBackupPlan(r.Context(), id, BackupTriggerManual, operatorSignature(user))
	if run != nil {
		severity := "success"
		if err != nil {
			severity = "error"
		}
		h.audit(r, user, audit.Entry{
			Action: "gitops.stack_backup.run", Severity: severity, EntityType: "stack_git_backup", EntityID: id,
			Details: fmt.Sprintf("status=%s commit=%s stacks=%d", run.Status, run.Commit, run.Stacks),
		})
	}
	if err != nil {
		h.app.Logger.Error("gitops: stack backup run failed", "error", err, "plan", id)
		writeBackupError(w, r, err, ErrGitopsBackupFailed)
		return
	}
	response.OK(w, run)
}

// HandleListBackupRuns lists the newest runs of a plan.
func (h *Handler) HandleListBackupRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := h.service.ListBackupRuns(r.Context(), chi.URLParam(r, "planId"))
	if err != nil {
		h.app.Logger.Error("gitops: listing backup runs failed", "error", err)
		writeBackupError(w, r, err, ErrGitopsBackupFailed)
		return
	}
	response.OK(w, runs)
}

// HandleListBackupCommits lists the restore points in the plan's repository.
func (h *Handler) HandleListBackupCommits(w http.ResponseWriter, r *http.Request) {
	commits, err := h.service.ListBackupCommits(r.Context(), chi.URLParam(r, "planId"))
	if err != nil {
		h.app.Logger.Error("gitops: listing backup commits failed", "error", err)
		writeBackupError(w, r, err, ErrGitopsBackupFailed)
		return
	}
	response.OK(w, commits)
}

// BackupRestorePlanInput selects the commit to preview; empty means the branch tip.
type BackupRestorePlanInput struct {
	Commit string `json:"commit"`
	Prune  bool   `json:"prune"`
}

// HandleBackupRestorePlan previews restoring one commit. It changes nothing.
func (h *Handler) HandleBackupRestorePlan(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in BackupRestorePlanInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	preview, err := h.service.PreviewBackupRestore(r.Context(), chi.URLParam(r, "planId"), in.Commit, in.Prune, h.configAuthorizer(r))
	if err != nil {
		h.app.Logger.Error("gitops: previewing a stack restore failed", "error", err)
		writeBackupError(w, r, err, ErrGitopsBackupRestoreFailed)
		return
	}
	response.OK(w, preview)
}

// HandleBackupRestoreApply applies a reviewed restore plan, step by step, each audited.
func (h *Handler) HandleBackupRestoreApply(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	id := chi.URLParam(r, "planId")
	var in BackupRestoreInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	auditStep := func(step ConfigApplyStep) {
		severity := "info"
		if step.Action == "delete" || step.Status == "failed" {
			severity = "warning"
		}
		h.audit(r, user, audit.Entry{
			Action: "gitops.stack_backup.restore." + step.Action, Severity: severity, EntityType: step.Kind,
			EntityID: step.EntityID, EntityName: step.Name, EnvironmentID: step.EnvironmentID,
			Details: "status=" + step.Status + " commit=" + in.Commit,
		})
	}
	out, err := h.service.ApplyBackupRestore(r.Context(), id, in, h.configAuthorizer(r), auditStep)
	if err != nil {
		h.app.Logger.Error("gitops: applying a stack restore failed", "error", err, "plan", id)
		writeBackupError(w, r, err, ErrGitopsBackupRestoreFailed)
		return
	}
	severity := "success"
	if out.Failed > 0 {
		severity = "error"
	}
	h.audit(r, user, audit.Entry{
		Action: "gitops.stack_backup.restore", Severity: severity, EntityType: "stack_git_backup", EntityID: id,
		Details: fmt.Sprintf("commit=%s applied=%d skipped=%d failed=%d prune=%t", in.Commit, out.Applied, out.Skipped, out.Failed, in.Prune),
	})
	response.OK(w, out.Result)
}
