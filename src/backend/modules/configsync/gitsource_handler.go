// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// gitWatchInterval is how often the watcher looks; each source's own interval
// decides whether a look reads the repository.
const gitWatchInterval = time.Minute

// GitHandler serves the Git source routes.
type GitHandler struct {
	app *router.AppDeps
	h   *Handler
	git *GitSync
}

// registerGitRoutes mounts /config-sync/git-source. Reading the settings and
// planning take the view key; saving, removing and applying take manage, and
// apply still re-checks every step's own kind key.
func registerGitRoutes(r *apispec.Router, gh *GitHandler, app *router.AppDeps) {
	view := rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncView)
	manage := rbac.RequireGlobalPermission(app.RBACService, rbac.PermConfigSyncManage)
	r.Route("/git-source", func(r *apispec.Router) {
		r.With(view).Get("/", gh.HandleGet, apispec.Response(GitSourceView{}))
		r.With(manage).Put("/", gh.HandleSave, apispec.Request(GitSourceInput{}), apispec.Response(GitSourceView{}))
		r.With(manage).Delete("/", gh.HandleDelete)
		r.With(view).Post("/plan", gh.HandlePlan, apispec.Request(GitPlanRequest{}), apispec.Response(GitPlanResult{}))
		r.With(manage).Post("/apply", gh.HandleApply, apispec.Request(GitApplyRequest{}), apispec.Response(GitApplyResult{}))
	})
}

// ownerAuthorizer asks RBAC as a stored user, with no request, so overrides,
// elevations and ABAC policies count exactly as they would for that person.
func ownerAuthorizer(app *router.AppDeps) OwnerAuthorizer {
	return ownerAuthorizerFor(app.RBACService.AuthorizeContext)
}

// ownerAuthorizerFor marks every question Unattended: there is no request, so a policy
// reading request.* (an IP allow-list deny) applies conservatively rather than not matching.
func ownerAuthorizerFor(authorize func(context.Context, rbac.AuthzRequest) (bool, error)) OwnerAuthorizer {
	return func(userID string) Authorizer {
		return func(ctx context.Context, envID string, perm rbac.Permission) (bool, error) {
			if perm == "" || userID == "" || authorize == nil {
				return false, nil
			}
			return authorize(ctx, rbac.AuthzRequest{UserID: userID, Permission: perm, EnvironmentID: envID, Unattended: true})
		}
	}
}

// unattendedAuditor writes an unattended step under the owner it ran as.
func unattendedAuditor(app *router.AppDeps) UnattendedAuditor {
	return func(ctx context.Context, userID, username string, k Kind, res StepResult) {
		id := res.EntityID
		if id == "" {
			id = res.ID
		}
		if err := app.AuditLog.RecordContext(ctx, userID, username, audit.Entry{
			Action: "config_sync." + res.Action, Severity: stepSeverity(res), EntityType: k.AuditEntity(),
			EntityID: id, EntityName: res.Name, EnvironmentID: res.EnvironmentID,
			Details: fmt.Sprintf("status=%s source=git unattended=true", res.Status),
		}); err != nil {
			app.Logger.Error("config sync: auditing an unattended step failed", "error", err)
		}
	}
}

func stepSeverity(res StepResult) string {
	if res.Action == ActionDelete || res.Status == StatusFailed || res.Widens {
		return "warning"
	}
	return "info"
}

// gitFailure answers the Git source's errors and reports whether it did.
func (gh *GitHandler) gitFailure(w http.ResponseWriter, r *http.Request, err error, op i18n.MsgCode) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrGitSourceMissing), errors.Is(err, ErrGitNotConfigured):
		response.NotFoundCode(w, r, ErrConfigSyncGitSourceMissing)
	case errors.Is(err, ErrGitSourceInvalid):
		response.BadRequestCause(w, r, ErrConfigSyncGitSourceInvalid, err)
	case errors.Is(err, ErrGitCommitMissing):
		response.NotFoundCode(w, r, ErrConfigSyncGitCommitMissing)
	case errors.Is(err, ErrBundleTooBig):
		response.BadRequestCode(w, r, ErrConfigSyncBundleTooLarge)
	case errors.Is(err, ErrBundle):
		response.BadRequestCause(w, r, ErrConfigSyncInvalidBundle, err)
	case errors.Is(err, ErrGitRead):
		gh.app.Logger.Error("config sync: reading the git source failed", "error", err)
		response.InternalErrorCause(w, r, ErrConfigSyncGitReadFailed, err)
	default:
		gh.app.Logger.Error("config sync: git source operation failed", "error", err)
		response.InternalErrorCause(w, r, op, err)
	}
	return true
}

// HandleGet returns the configured source and what the watcher last saw.
func (gh *GitHandler) HandleGet(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	src, err := gh.git.Source(r.Context())
	if gh.gitFailure(w, r, err, ErrConfigSyncGitReadFailed) {
		return
	}
	response.OK(w, GitSourceView{Source: src})
}

// HandleSave stores the source with the caller as its owner.
func (gh *GitHandler) HandleSave(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var in GitSourceInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	src, err := gh.git.SaveSource(r.Context(), in, user.ID, user.Username)
	if gh.gitFailure(w, r, err, ErrConfigSyncGitSaveFailed) {
		return
	}
	gh.app.AuditLog.Log(r, audit.Entry{
		Action: "config_sync.git_source.save", Severity: "info", EntityType: "config_sync", EntityID: src.RepoID,
		Details: fmt.Sprintf("branch=%s path=%s mode=%s prune=%t enabled=%t", src.Branch, src.Path, src.Mode, src.Prune, src.Enabled),
	})
	response.OK(w, GitSourceView{Source: src})
}

// HandleDelete removes the source; nothing it applied is undone.
func (gh *GitHandler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	removed, err := gh.git.DeleteSource(r.Context())
	if gh.gitFailure(w, r, err, ErrConfigSyncGitSaveFailed) {
		return
	}
	if !removed {
		response.NotFoundCode(w, r, ErrConfigSyncGitSourceMissing)
		return
	}
	gh.app.AuditLog.Log(r, audit.Entry{Action: "config_sync.git_source.delete", Severity: "warning", EntityType: "config_sync"})
	response.OK(w, GitSourceView{})
}

// HandlePlan plans the branch head, or one named commit, as the caller.
func (gh *GitHandler) HandlePlan(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req GitPlanRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	out, err := gh.git.PlanCommit(r.Context(), req.Commit, gh.h.authorizer(r))
	if gh.gitFailure(w, r, err, ErrConfigSyncPlanFailed) {
		return
	}
	response.OK(w, out)
}

// HandleApply applies a reviewed plan of one pinned commit, audited per step.
func (gh *GitHandler) HandleApply(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req GitApplyRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	started := time.Now()
	auditStep := func(k Kind, res StepResult) {
		id := res.EntityID
		if id == "" {
			id = res.ID
		}
		gh.app.AuditLog.Log(r, audit.Entry{
			Action: "config_sync." + res.Action, Severity: stepSeverity(res), EntityType: k.AuditEntity(),
			EntityID: id, EntityName: res.Name, EnvironmentID: res.EnvironmentID,
			Details: fmt.Sprintf("status=%s source=git commit=%s fingerprint=%s", res.Status, req.Commit, req.Fingerprint),
		})
	}
	out, err := gh.git.ApplyCommit(r.Context(), req, gh.h.authorizer(r), auditStep)
	if src, serr := gh.git.Source(r.Context()); serr == nil && src != nil {
		gh.h.recordRun(r, ApplyRequest{Prune: src.Prune, Fingerprint: req.Fingerprint}, started, out.Result, err)
	}
	if gh.h.refuseApply(w, r, err) || gh.gitFailure(w, r, err, ErrConfigSyncApplyFailed) {
		return
	}
	gh.app.RBACService.InvalidateCache("")
	severity := "success"
	if out.Result.Failed > 0 {
		severity = "error"
	}
	gh.app.AuditLog.Log(r, audit.Entry{
		Action: "config_sync.apply", Severity: severity, EntityType: "config_sync", EntityID: req.Fingerprint,
		Details: fmt.Sprintf("source=git commit=%s applied=%d skipped=%d failed=%d", out.Commit,
			out.Result.Applied, out.Result.Skipped, out.Result.Failed),
	})
	response.OK(w, out)
}
