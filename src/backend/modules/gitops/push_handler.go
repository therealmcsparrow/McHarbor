// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxPushBody bounds what an unauthenticated caller can make the server read; a push payload of
// twenty commits with 2,048 files each stays well under it.
const maxPushBody = 8 << 20

// HandlePushWebhook receives GitHub, Gitea and GitLab push events for one repository. The route
// is public because a forge cannot present a session; the signature over the raw body, checked
// against the repository's own secret, is what authenticates it before anything is read.
func (h *Handler) HandlePushWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPushBody+1))
	if err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if len(body) > maxPushBody {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	repoID := r.URL.Query().Get("repo")
	if repoID == "" {
		response.BadRequestCode(w, r, ErrGitOpsRepoMissing)
		return
	}
	out, err := h.service.ReceivePush(r.Context(), PushRequest{RepoID: repoID, Header: r.Header, Body: body})
	switch {
	case errors.Is(err, ErrWebhookSecretMissing), errors.Is(err, ErrWebhookSignatureInvalid):
		h.app.Logger.Warn("gitops: push webhook refused", "repo", repoID, "error", err)
		response.UnauthorizedCode(w, r, ErrGitOpsWebhookSignatureBad)
		return
	case errors.Is(err, ErrPushReplay):
		h.app.Logger.Info("gitops: push webhook replay refused", "repo", repoID)
		response.ConflictCode(w, r, ErrGitopsPushReplay)
		return
	case errors.Is(err, ErrPushPayload):
		h.app.Logger.Warn("gitops: push webhook payload unreadable", "repo", repoID, "error", err)
		response.BadRequestCause(w, r, ErrGitopsPushPayload, err)
		return
	case err != nil:
		h.app.Logger.Error("gitops: push webhook error", "repo", repoID, "error", err)
		response.InternalErrorCause(w, r, ErrGitopsPushFailed, err)
		return
	}
	if h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "gitops.push_received",
			Severity:   "info",
			EntityType: "git_repo",
			EntityID:   repoID,
			Details:    "branch=" + out.Branch + " commit=" + out.Commit + " status=" + out.Status + " mode=" + out.Mode,
		})
	}
	// A delivery that queued work is accepted, not finished: the forge needs nothing more from us.
	if out.Status == pushAccepted {
		writeAccepted(w, r, out)
		return
	}
	response.OK(w, out)
}

// writeAccepted answers 202 with the usual envelope.
func writeAccepted(w http.ResponseWriter, r *http.Request, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	body := response.APIResponse{Success: true, Data: data, Version: response.EnvelopeVersion, RequestID: requestid.From(r.Context())}
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Debug("gitops: writing a response failed", "error", err)
	}
}

// requireStackManage answers 403 and reports false unless userID holds stacks.manage on the stack.
func (h *Handler) requireStackManage(w http.ResponseWriter, r *http.Request, userID, name string) bool {
	return h.requireStackManageFor(w, r, userID, name, ErrGitopsPushNeedsStacks)
}

// requireStackManageFor is requireStackManage answering denied with code.
func (h *Handler) requireStackManageFor(w http.ResponseWriter, r *http.Request, userID, name string, denied i18n.MsgCode) bool {
	allowed, err := h.service.CanManageStack(r.Context(), userID, name)
	if err != nil {
		h.app.Logger.Error("gitops: checking stacks.manage failed", "error", err, "stack", name)
		response.InternalErrorCause(w, r, ErrGitopsWritebackSaveFailed, err)
		return false
	}
	if !allowed {
		response.ForbiddenCode(w, r, denied)
		return false
	}
	return true
}

// requireRepoStacksManage answers 403 and reports false unless userID holds stacks.manage on
// every stack of the repository that redeploys on push.
func (h *Handler) requireRepoStacksManage(w http.ResponseWriter, r *http.Request, userID, repoID string) bool {
	allowed, err := h.service.CanManageRepoStacks(r.Context(), userID, repoID)
	if err != nil {
		h.app.Logger.Error("gitops: checking stacks.manage for a repository failed", "error", err, "repo", repoID)
		response.InternalErrorCause(w, r, ErrGitOpsUpdateFailed, err)
		return false
	}
	if !allowed {
		response.ForbiddenCode(w, r, ErrGitopsPushSecretNeedsStacks)
		return false
	}
	return true
}

// sourceChange reports whether in alters the repository, branch or file paths of the source.
func sourceChange(existing *StackSource, in StackSourceInput) bool {
	next := in
	if err := normalizeSourceInput(&next); err != nil {
		return true
	}
	return next.RepoID != existing.RepoID || next.Branch != existing.Branch ||
		next.ComposePath != existing.ComposePath || next.EnvPath != existing.EnvPath
}

// HandleListPushDeliveries lists the newest push deliveries of a repository.
func (h *Handler) HandleListPushDeliveries(w http.ResponseWriter, r *http.Request) {
	if user := auth.RequireAuth(r); user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	repoID := chi.URLParam(r, "repoId")
	deliveries, err := h.service.ListPushDeliveries(r.Context(), repoID)
	if err != nil {
		h.app.Logger.Error("gitops: listing push deliveries failed", "error", err, "repo", repoID)
		response.InternalErrorCause(w, r, ErrGitopsPushListFailed, err)
		return
	}
	response.OK(w, deliveries)
}

// pushSettingsChange reports whether in alters Redeploy on push or the watched paths against
// what the stack has now (nothing, when it is not linked yet).
func pushSettingsChange(existing *StackSource, in StackSourceInput) bool {
	onPush, watch := false, []string{}
	if existing != nil {
		onPush, watch = existing.RedeployOnPush, existing.WatchPaths
	}
	if in.RedeployOnPush != nil && *in.RedeployOnPush != onPush {
		return true
	}
	if in.WatchPaths != nil {
		clean, err := cleanWatchPaths(*in.WatchPaths)
		return err != nil || !slices.Equal(clean, watch)
	}
	return false
}
