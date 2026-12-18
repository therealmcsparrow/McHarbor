// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// AttachWriteback wires the stack writeback dependencies into svc, the service
// gitops.Mount returned; main calls it after gitops.Mount, once the adapter over
// the stacks and git modules exists.
func AttachWriteback(app *router.AppDeps, svc *Service, deps WritebackDeps) {
	if svc == nil {
		app.Logger.Warn("gitops: the module is not mounted; stack writeback stays unavailable")
		return
	}
	svc.AttachWritebackDeps(deps)
}

// writeWritebackError maps a writeback failure to its i18n code. The caller has
// already logged the real error.
func writeWritebackError(w http.ResponseWriter, r *http.Request, err error, fallback i18n.MsgCode) {
	var conflict *ConflictError
	switch {
	case errors.As(err, &conflict):
		response.ErrCodeWithData(w, r, http.StatusConflict, ErrGitopsWritebackConflict, conflict.Conflict)
	case errors.Is(err, ErrPushSelfTarget):
		response.BadRequestCode(w, r, ErrGitopsPushSelfTarget)
	case errors.Is(err, ErrPushUnavailable):
		response.ServiceUnavailableCode(w, r, ErrGitopsWritebackUnavailable)
	case errors.Is(err, ErrWritebackUnavailable), errors.Is(err, ErrForgeOffline):
		response.ServiceUnavailableCode(w, r, ErrGitopsWritebackUnavailable)
	case errors.Is(err, ErrWritebackNotLinked):
		response.NotFoundCode(w, r, ErrGitopsWritebackNotLinked)
	case errors.Is(err, ErrWritebackStackNotFound):
		response.NotFoundCode(w, r, ErrGitopsWritebackStackNotFound)
	case errors.Is(err, ErrWritebackRepoNotFound):
		response.BadRequestCode(w, r, ErrGitopsWritebackRepoNotFound)
	case errors.Is(err, ErrWritebackInvalid):
		response.BadRequestCause(w, r, ErrGitopsWritebackInvalid, err)
	case errors.Is(err, ErrWritebackOff):
		response.BadRequestCode(w, r, ErrGitopsWritebackOff)
	case errors.Is(err, ErrWritebackPinnedValue):
		response.BadRequestCode(w, r, ErrGitopsWritebackPinnedValue)
	case errors.Is(err, ErrWritebackCredential):
		response.BadRequestCause(w, r, ErrGitopsWritebackLeakGuard, err)
	case errors.Is(err, ErrWritebackUnsafePath):
		response.BadRequestCause(w, r, ErrGitopsWritebackUnsafePath, err)
	default:
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// HandleGetStackSource returns the Git source a stack is linked to.
func (h *Handler) HandleGetStackSource(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	name := chi.URLParam(r, "name")
	src, err := h.service.StackSourceFor(r.Context(), name)
	if err != nil {
		if !errors.Is(err, ErrWritebackNotLinked) {
			h.app.Logger.Error("gitops: reading a stack's Git source failed", "error", err, "stack", name)
		}
		writeWritebackError(w, r, err, ErrGitopsWritebackFailed)
		return
	}
	response.OK(w, src)
}

// HandleSetStackSource links a stack to a repository or changes the link.
func (h *Handler) HandleSetStackSource(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	name := chi.URLParam(r, "name")
	var in StackSourceInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	// Redeploy on push lets a git push deploy this stack, so changing it takes stacks.manage on
	// the stack as well as the gitops key the route already required.
	// While it is on, every edit of the source decides what a push deploys, so every edit needs it too.
	existing, lerr := h.service.StackSourceFor(r.Context(), name)
	if lerr != nil && !errors.Is(lerr, ErrWritebackNotLinked) {
		h.app.Logger.Error("gitops: reading a stack's Git source failed", "error", lerr, "stack", name)
		writeWritebackError(w, r, lerr, ErrGitopsWritebackSaveFailed)
		return
	}
	if pushSettingsChange(existing, in) || (existing != nil && existing.RedeployOnPush && sourceChange(existing, in)) {
		if !h.requireStackManage(w, r, user.ID, name) {
			return
		}
	}
	src, err := h.service.SetStackSource(r.Context(), name, user.ID, in)
	if err != nil {
		h.app.Logger.Error("gitops: saving a stack's Git source failed", "error", err, "stack", name)
		writeWritebackError(w, r, err, ErrGitopsWritebackSaveFailed)
		return
	}
	h.audit(r, user, audit.Entry{
		Action:     "gitops.stack_source.set",
		Severity:   "info",
		EntityType: "stack",
		EntityID:   src.StackID,
		EntityName: name,
		Details:    "repo=" + src.RepoID + " branch=" + src.Branch + " writeback=" + src.Writeback + " redeployOnPush=" + strconv.FormatBool(src.RedeployOnPush),
	})
	response.OK(w, src)
}

// HandleDeleteStackSource unlinks a stack from its repository.
func (h *Handler) HandleDeleteStackSource(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	name := chi.URLParam(r, "name")
	// Unlinking switches Redeploy on push off, which is the same decision as toggling it.
	// When the source cannot be read for any reason but "not linked" it is not known to be off, so
	// the check fails closed.
	existing, lerr := h.service.StackSourceFor(r.Context(), name)
	unknown := lerr != nil && !errors.Is(lerr, ErrWritebackNotLinked)
	if unknown || (lerr == nil && existing.RedeployOnPush) {
		if !h.requireStackManage(w, r, user.ID, name) {
			return
		}
	}
	stackID, err := h.service.DeleteStackSource(r.Context(), name)
	if err != nil {
		h.app.Logger.Error("gitops: unlinking a stack's Git source failed", "error", err, "stack", name)
		writeWritebackError(w, r, err, ErrGitopsWritebackSaveFailed)
		return
	}
	h.audit(r, user, audit.Entry{
		Action:     "gitops.stack_source.unlinked",
		Severity:   "info",
		EntityType: "stack",
		EntityID:   stackID,
		EntityName: name,
	})
	response.NoContent(w)
}

// HandleStackWriteback commits a stack's saved compose and env to its repository.
func (h *Handler) HandleStackWriteback(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	name := chi.URLParam(r, "name")
	var in WritebackInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.service.Writeback(r.Context(), name, operatorSignature(user), in)
	if err != nil {
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			h.audit(r, user, audit.Entry{
				Action:     "gitops.writeback.conflict",
				Severity:   "warning",
				EntityType: "stack",
				EntityName: name,
				Details:    "branch=" + conflict.Conflict.Branch + " remote=" + conflict.Conflict.RemoteCommit + " recorded=" + conflict.Conflict.RecordedCommit,
			})
		} else {
			h.app.Logger.Error("gitops: stack writeback failed", "error", err, "stack", name)
		}
		writeWritebackError(w, r, err, ErrGitopsWritebackFailed)
		return
	}
	stackID := ""
	if src, srcErr := h.service.StackSourceFor(r.Context(), name); srcErr == nil {
		stackID = src.StackID
	}
	details := "mode=" + res.Mode + " branch=" + res.Branch + " commit=" + res.Commit
	if res.Unchanged {
		details += " unchanged"
	}
	if res.PullRequestURL != "" {
		details += " pr=" + res.PullRequestURL
	}
	h.audit(r, user, audit.Entry{
		Action:     "gitops.writeback",
		Severity:   "info",
		EntityType: "stack",
		EntityID:   stackID,
		EntityName: name,
		Details:    details,
	})
	response.OK(w, res)
}

// operatorSignature reads the author from the authenticated user's record, never
// from the request, so no caller can name a different author.
func operatorSignature(user *auth.User) WritebackAuthor {
	name := user.Username
	if user.DisplayName != nil && strings.TrimSpace(*user.DisplayName) != "" {
		name = strings.TrimSpace(*user.DisplayName)
	}
	email := ""
	if user.Email != nil {
		email = strings.TrimSpace(*user.Email)
	}
	return WritebackAuthor{Username: user.Username, Name: name, Email: email}
}

func (h *Handler) audit(r *http.Request, user *auth.User, entry audit.Entry) {
	if h.app.AuditLog == nil {
		return
	}
	if err := h.app.AuditLog.RecordContext(r.Context(), user.ID, user.Username, entry); err != nil {
		h.app.Logger.Warn("gitops: auditing failed", "action", entry.Action, "error", err)
	}
}

// HandleMergeStackPullRequest merges the pull request a stack's last PR-mode writeback opened.
func (h *Handler) HandleMergeStackPullRequest(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	name := chi.URLParam(r, "name")
	res, err := h.service.MergePullRequest(r.Context(), name)
	if err != nil {
		h.app.Logger.Error("gitops: merging a stack's pull request failed", "error", err, "stack", name)
		switch {
		case errors.Is(err, ErrMergeNoPullRequest):
			response.ConflictCode(w, r, ErrGitopsMergeNoPullRequest)
		case errors.Is(err, ErrMergeRefused):
			response.ConflictCause(w, r, ErrGitopsMergeRefused, err)
		case errors.Is(err, ErrMergeForgeDenied):
			response.BadRequestCause(w, r, ErrGitopsMergeForgeDenied, err)
		default:
			writeWritebackError(w, r, err, ErrGitopsMergeFailed)
		}
		return
	}
	stackID := ""
	if src, srcErr := h.service.StackSourceFor(r.Context(), name); srcErr == nil {
		stackID = src.StackID
	}
	h.audit(r, user, audit.Entry{
		Action:     "gitops.pull_request.merge",
		Severity:   "warning",
		EntityType: "stack",
		EntityID:   stackID,
		EntityName: name,
		Details:    "provider=" + res.Provider + " number=" + res.Number + " pr=" + res.PullRequestURL,
	})
	response.OK(w, res)
}
