// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/gitssh"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Handler holds dependencies for git HTTP handlers.
type Handler struct {
	app     *router.AppDeps
	service *Service
}

// NewHandler creates a new git handler.
func NewHandler(app *router.AppDeps) *Handler {
	svc := NewService(app.DB, app.Encryption)
	if app.RBACService != nil {
		svc.WithAuthorizer(app.RBACService.DenyAware())
	}
	return &Handler{app: app, service: svc}
}

// respondLinkError answers a link failure with its i18n code and reports
// whether it was one; a 403 carries no cause, every other status does.
func (h *Handler) respondLinkError(w http.ResponseWriter, r *http.Request, err error) bool {
	if secrets.RespondExpired(w, r, h.expiryViewer(), ErrGitSecretExpired, ErrGitSecretExpiredHidden, err) {
		return true
	}
	code, status, ok := linkErrorStatus(err)
	if !ok {
		return false
	}
	switch status {
	case http.StatusForbidden:
		response.ForbiddenCode(w, r, code)
	case http.StatusBadRequest:
		response.BadRequestCause(w, r, code, err)
	case http.StatusNotFound:
		response.NotFoundCause(w, r, code, err)
	default:
		response.ConflictCause(w, r, code, err)
	}
	return true
}

func actingUserID(r *http.Request) string {
	if u := auth.RequireAuth(r); u != nil {
		return u.ID
	}
	return ""
}

// auditLink records a link or unlink of one credential field against the repository row.
func (h *Handler) auditLink(r *http.Request, action string, repo *Repo, field, secretID string) {
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     action,
		EntityType: "git_repo",
		EntityID:   repo.ID,
		EntityName: repo.Name,
		Details:    "field=" + field + " secret=" + secretID,
	})
}

// auditLinkChanges records each link or unlink a create or update carried.
func (h *Handler) auditLinkChanges(r *http.Request, repo *Repo, changes LinkChanges) {
	for field, change := range map[string]LinkChange{
		fieldCredential: changes.Credential, fieldAPIToken: changes.APIToken, fieldPassphrase: changes.Passphrase,
	} {
		if change.LinkedSecretID != "" {
			h.auditLink(r, "link_git_credential", repo, field, change.LinkedSecretID)
		}
		if change.Unlinked {
			h.auditLink(r, "unlink_git_credential", repo, field, "")
		}
	}
}

// HandleListRepos returns a paginated list of git repositories.
func (h *Handler) HandleListRepos(w http.ResponseWriter, r *http.Request) {
	page, perPage := response.ParsePagination(r)

	items, total, err := h.service.ListReposContext(r.Context(), page, perPage)
	if err != nil {
		h.app.Logger.Error("git: list repos error", "error", err)
		response.InternalErrorCause(w, r, ErrGitListFailed, err)
		return
	}

	response.Paginated(w, items, total, page, perPage)
}

// HandleGetRepo returns a single git repo.
func (h *Handler) HandleGetRepo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	repo, err := h.service.RepoByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("git: get repo error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrGitFailed, err)
		return
	}
	if repo == nil {
		response.NotFoundCode(w, r, ErrGitNotFound)
		return
	}

	response.OK(w, repo)
}

// HandleCreateRepo adds a new git repository.
func (h *Handler) HandleCreateRepo(w http.ResponseWriter, r *http.Request) {
	var input CreateRepoInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	if input.Name == "" {
		response.BadRequestCode(w, r, ErrGitNameRequired)
		return
	}
	if input.URL == "" {
		response.BadRequestCode(w, r, ErrGitUrlRequired)
		return
	}

	repo, err := h.service.CreateRepo(r.Context(), actingUserID(r), input)
	if code, ok := accessCode(err); ok {
		response.BadRequestCause(w, r, code, err)
		return
	}
	if err != nil {
		h.app.Logger.Error("git: create repo error", "error", err)
		if h.respondLinkError(w, r, err) {
			return
		}
		response.InternalErrorCause(w, r, ErrGitCreateFailed, err)
		return
	}

	h.auditLinkChanges(r, repo, LinkChanges{
		Credential: LinkChange{LinkedSecretID: trimmedID(input.CredentialRefSecretID)},
		APIToken:   LinkChange{LinkedSecretID: trimmedID(input.APITokenSecretID)},
		Passphrase: LinkChange{LinkedSecretID: trimmedID(input.SSHPassphraseSecretID)},
	})
	response.Created(w, repo)
}

// HandleUpdateRepo updates an existing git repo.
func (h *Handler) HandleUpdateRepo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var input UpdateRepoInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	repo, changes, err := h.service.UpdateRepo(r.Context(), actingUserID(r), id, input)
	if err != nil && repo != nil {
		// A link step failed after the column writes committed: what did complete is on record.
		h.auditLinkChanges(r, repo, changes)
	}
	if errors.Is(err, ErrRepoNotFound) {
		response.NotFoundCode(w, r, ErrGitNotFound)
		return
	}
	if code, ok := accessCode(err); ok {
		response.BadRequestCause(w, r, code, err)
		return
	}
	if err != nil {
		h.app.Logger.Error("git: update repo error", "error", err, "id", id)
		if h.respondLinkError(w, r, err) {
			return
		}
		response.InternalErrorCause(w, r, ErrGitUpdateFailed, err)
		return
	}
	if repo == nil {
		response.NotFoundCode(w, r, ErrGitNotFound)
		return
	}
	h.auditLinkChanges(r, repo, changes)

	response.OK(w, repo)
}

// HandleDeleteRepo removes a git repo.
func (h *Handler) HandleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.service.DeleteRepo(r.Context(), id); err != nil {
		h.app.Logger.Error("git: delete repo error", "error", err, "id", id)
		if errors.Is(err, ErrRepoNotFound) {
			response.NotFoundCause(w, r, ErrGitNotFound, err)
			return
		}
		response.InternalErrorCause(w, r, ErrGitFailed, err)
		return
	}

	response.NoContent(w)
}

// HandleSync triggers a git sync for a repository.
func (h *Handler) HandleSync(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	repo, err := h.service.RepoByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("git: sync lookup error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrGitFailed, err)
		return
	}
	if repo == nil {
		response.NotFoundCode(w, r, ErrGitNotFound)
		return
	}

	result, syncErr := h.service.Sync(r.Context(), repo, h.app.Config.DataDir)
	if syncErr != nil {
		// The transport error names hosts, paths and sometimes the
		// credential that failed, so it is logged and not returned.
		h.app.Logger.Error("git: sync failed", "error", syncErr, "repoId", id, "branch", repo.Branch)
		if markErr := h.service.MarkSynced(r.Context(), id, syncErr.Error()); markErr != nil {
			h.app.Logger.Error("git: recording sync failure", "error", markErr, "repoId", id)
		}
		if _, depErr := h.service.CreateDeployment(r.Context(), id, "", repo.Branch, DeploymentFailure, "Sync failed"); depErr != nil {
			h.app.Logger.Error("git: create deployment error", "error", depErr, "repoId", id)
		}
		if h.respondLinkError(w, r, syncErr) {
			return
		}
		if code, ok := accessCode(syncErr); ok {
			response.BadRequestCause(w, r, code, syncErr)
			return
		}
		response.InternalErrorCause(w, r, ErrGitSyncFailed, syncErr)
		return
	}

	if err := h.service.MarkSynced(r.Context(), id, ""); err != nil {
		h.app.Logger.Error("git: marking synced", "error", err, "repoId", id)
	}
	deployment, deployErr := h.service.CreateDeployment(r.Context(),
		id, result.CommitSHA, result.Branch, DeploymentSuccess, "Sync completed")
	if deployErr != nil {
		h.app.Logger.Error("git: create deployment error", "error", deployErr, "repoId", id)
		response.InternalErrorCause(w, r, ErrGitFailed, deployErr)
		return
	}

	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "git_sync",
		EntityType: "git_repo",
		EntityID:   id,
		EntityName: repo.Name,
		Details:    "branch=" + result.Branch + " commit=" + result.CommitSHA,
	})

	response.OK(w, map[string]any{
		"repo":       repo,
		"deployment": deployment,
		"commitSha":  result.CommitSHA,
	})
}

// HandleListDeployments returns deployments for a repo.
func (h *Handler) HandleListDeployments(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	page, perPage := response.ParsePagination(r)

	items, total, err := h.service.ListDeployments(r.Context(), id, page, perPage)
	if err != nil {
		h.app.Logger.Error("git: list deployments error", "error", err, "repoId", id)
		response.InternalErrorCause(w, r, ErrGitListFailed, err)
		return
	}

	response.Paginated(w, items, total, page, perPage)
}

// FetchHostKeyInput is the request body for reading a Git server's SSH host keys.
type FetchHostKeyInput struct {
	URL string `json:"url"`
}

// FetchHostKeyResult lists the host keys a server offered; nothing is stored until the
// operator saves one with the repository.
type FetchHostKeyResult struct {
	URL  string              `json:"url"`
	Keys []gitssh.OfferedKey `json:"keys"`
}

// HandleFetchHostKey connects to an SSH Git server and returns its host keys with their
// SHA256 fingerprints for the operator to confirm. It stores nothing.
func (h *Handler) HandleFetchHostKey(w http.ResponseWriter, r *http.Request) {
	var input FetchHostKeyInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if input.URL == "" {
		response.BadRequestCode(w, r, ErrGitUrlRequired)
		return
	}
	keys, err := h.service.FetchHostKeys(r.Context(), input.URL)
	if err != nil {
		if code, ok := accessCode(err); ok {
			response.BadRequestCause(w, r, code, err)
			return
		}
		h.app.Logger.Error("git: fetching host keys failed", "error", err)
		if errors.Is(err, ErrRemoteOffline) {
			response.ServiceUnavailableCause(w, r, ErrGitSSHFetchHostKeyFailed, err)
			return
		}
		response.ErrCodeCause(w, r, http.StatusBadGateway, ErrGitSSHFetchHostKeyFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "git_fetch_host_key",
		EntityType: "git_repo",
		EntityName: input.URL,
		Details:    fmt.Sprintf("offered=%d", len(keys)),
	})
	response.OK(w, FetchHostKeyResult{URL: input.URL, Keys: keys})
}
