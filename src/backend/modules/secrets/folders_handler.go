// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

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
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// callerID is the signed-in user's id, "" when there is none.
func callerID(r *http.Request) string {
	if user := auth.UserFromContext(r.Context()); user != nil {
		return user.ID
	}
	return ""
}

// permitted runs the folder half of Authorize for a /secrets/{id} route whose gate has settled the
// role grant. A caller who may not even view the secret gets the same 404 a missing one gets; one
// who may view it but not take action gets a 403 and a warning audit row. It writes the response
// on refusal and reports whether the handler may go on.
func (h *Handler) permitted(w http.ResponseWriter, r *http.Request, sec *coresecrets.Secret, action coresecrets.Action, fallback i18n.MsgCode) bool {
	uid := callerID(r)
	err := h.service.Authorize(r.Context(), coresecrets.AccessRequest{UserID: uid, Secret: sec, Action: coresecrets.ActionView, RoleChecked: true})
	if errors.Is(err, coresecrets.ErrAccessDenied) {
		response.NotFoundCode(w, r, ErrSecretNotFound)
		return false
	}
	if err != nil {
		h.respondServiceError(w, r, "access", err, fallback)
		return false
	}
	if action == coresecrets.ActionView {
		return true
	}
	err = h.service.Authorize(r.Context(), coresecrets.AccessRequest{UserID: uid, Secret: sec, Action: action, RoleChecked: true})
	if errors.Is(err, coresecrets.ErrAccessDenied) {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "secret_access_denied",
			Severity:   "warning",
			EntityType: "secret",
			EntityID:   sec.ID,
			EntityName: sec.Name,
			Details:    "action=" + string(action) + " reason=folder_grant" + groupDetail(sec),
		})
		response.ForbiddenCode(w, r, ErrSecretFolderDenied)
		return false
	}
	if err != nil {
		h.respondServiceError(w, r, "access", err, fallback)
		return false
	}
	return true
}

// loadSecret reads the secret the route's {id} names and checks the caller may take action on it.
func (h *Handler) loadSecret(w http.ResponseWriter, r *http.Request, op string, action coresecrets.Action, fallback i18n.MsgCode) (*coresecrets.Secret, bool) {
	sec, err := h.service.ByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.respondServiceError(w, r, op, err, fallback)
		return nil, false
	}
	if !h.permitted(w, r, sec, action, fallback) {
		return nil, false
	}
	return sec, true
}

// createLifecycleDetail names the lifecycle fields a create set, for its audit row.
func createLifecycleDetail(req coresecrets.CreateRequest) string {
	var set []string
	if strings.TrimSpace(req.ExpiresAt) != "" {
		set = append(set, "expiresAt")
	}
	if req.RotateEveryDays != 0 {
		set = append(set, "rotateEveryDays")
	}
	if len(req.Tags) > 0 {
		set = append(set, "tags")
	}
	if len(set) == 0 {
		return ""
	}
	return " lifecycle=" + strings.Join(set, ",")
}

// respondFolderError maps the folder, tag and lifecycle errors; it reports whether it answered.
func respondFolderError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, coresecrets.ErrAccessLockMissing):
		response.ServiceUnavailableCause(w, r, ErrSecretAccessLockMissing, err)
	case errors.Is(err, coresecrets.ErrMoveWidensAccess):
		response.ForbiddenCode(w, r, ErrSecretFolderRenameWidens)
	case errors.Is(err, coresecrets.ErrAccessDenied):
		response.ForbiddenCode(w, r, ErrSecretFolderDenied)
	case errors.Is(err, coresecrets.ErrFolderInvalid):
		response.BadRequestCode(w, r, ErrSecretFolderInvalid)
	case errors.Is(err, coresecrets.ErrFolderNotEmpty):
		response.ConflictCode(w, r, ErrSecretFolderNotEmpty)
	case errors.Is(err, coresecrets.ErrFolderExists):
		response.ConflictCode(w, r, ErrSecretFolderExists)
	case errors.Is(err, coresecrets.ErrFolderNotFound):
		response.NotFoundCode(w, r, ErrSecretFolderNotFound)
	case errors.Is(err, coresecrets.ErrGrantInvalid):
		response.BadRequestCode(w, r, ErrSecretGrantInvalid)
	case errors.Is(err, coresecrets.ErrTagInvalid):
		response.BadRequestCode(w, r, ErrSecretTagInvalid)
	case errors.Is(err, coresecrets.ErrExpiryInvalid):
		response.BadRequestCode(w, r, ErrSecretExpiryInvalid)
	case errors.Is(err, coresecrets.ErrRotationInvalid):
		response.BadRequestCode(w, r, ErrSecretRotationInvalid)
	case errors.Is(err, coresecrets.ErrBulkInvalid):
		response.BadRequestCode(w, r, ErrSecretBulkInvalid)
	default:
		return false
	}
	return true
}

// HandleListFolders returns the folder tree the caller may see.
// GET /api/secrets/folders
func (h *Handler) HandleListFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := h.service.ListFolders(r.Context(), callerID(r), response.ParseEnvID(r))
	if err != nil {
		h.respondServiceError(w, r, "folders", err, ErrSecretFolderFailed)
		return
	}
	response.OK(w, folders)
}

// HandleCreateFolder creates an empty folder object.
// POST /api/secrets/folders
func (h *Handler) HandleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var req coresecrets.FolderRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	path := coresecrets.NormalizeFolderPath(req.Path)
	if err := h.service.CreateFolder(r.Context(), callerID(r), response.ParseEnvID(r), path); err != nil {
		h.respondServiceError(w, r, "create folder", err, ErrSecretFolderFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "secret_folder_created", EntityType: "secret_folder", EntityID: path, EntityName: path})
	response.OKMsg(w, r, MsgSecretFolderCreated)
}

// HandleDeleteFolder deletes an empty folder object and its grants.
// DELETE /api/secrets/folders?path=
func (h *Handler) HandleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	path := coresecrets.NormalizeFolderPath(r.URL.Query().Get("path"))
	if err := h.service.DeleteFolder(r.Context(), callerID(r), response.ParseEnvID(r), path); err != nil {
		h.respondServiceError(w, r, "delete folder", err, ErrSecretFolderFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "secret_folder_deleted", Severity: "warning", EntityType: "secret_folder", EntityID: path, EntityName: path})
	response.OKMsg(w, r, MsgSecretFolderDeleted)
}

// HandleRenameFolder moves a folder, everything in it and its grants to a new path.
// POST /api/secrets/folders/rename
func (h *Handler) HandleRenameFolder(w http.ResponseWriter, r *http.Request) {
	var req coresecrets.FolderRenameRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	moved, err := h.service.RenameFolder(r.Context(), callerID(r), response.ParseEnvID(r), req.From, req.To)
	if err != nil {
		h.respondServiceError(w, r, "rename folder", err, ErrSecretFolderFailed)
		return
	}
	from, to := coresecrets.NormalizeFolderPath(req.From), coresecrets.NormalizeFolderPath(req.To)
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "secret_folder_renamed", Severity: "warning", EntityType: "secret_folder", EntityID: to, EntityName: to,
		Details: "from=" + from + " to=" + to + " secrets=" + strconv.Itoa(moved.Secrets) + " folders=" + strconv.Itoa(moved.Folders),
	})
	if len(moved.Widened) > 0 {
		// A rename that changes who may reach the secrets inside is a grant change in effect.
		h.app.AuditLog.Log(r, audit.Entry{
			Action: "secret_folder_rename_widened", Severity: "warning", EntityType: "secret_folder", EntityID: to, EntityName: to,
			Details: "from=" + from + " to=" + to + " gains=" + strings.Join(moved.Widened, "; "),
		})
	}
	response.OK(w, moved)
}

// HandleGetFolderGrants returns one folder's grants.
// GET /api/secrets/folders/grants?path=
func (h *Handler) HandleGetFolderGrants(w http.ResponseWriter, r *http.Request) {
	grants, err := h.service.FolderGrants(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		h.respondServiceError(w, r, "folder grants", err, ErrSecretFolderFailed)
		return
	}
	response.OK(w, grants)
}

// HandlePutFolderGrants replaces one folder's grants. A grant change decides who may read
// credentials, so every one is audited at warning with the set before and after.
// PUT /api/secrets/folders/grants
func (h *Handler) HandlePutFolderGrants(w http.ResponseWriter, r *http.Request) {
	var req coresecrets.FolderGrantsRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	path := coresecrets.NormalizeFolderPath(req.Path)
	before, after, err := h.service.SetFolderGrants(r.Context(), callerID(r), path, req.Grants)
	if err != nil {
		h.respondServiceError(w, r, "set folder grants", err, ErrSecretFolderFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "secret_folder_grants_changed", Severity: "warning", EntityType: "secret_folder", EntityID: path, EntityName: path,
		Details: "before=" + coresecrets.GrantSummary(before) + " after=" + coresecrets.GrantSummary(after),
	})
	response.OK(w, after)
}

// HandleBulk moves and tags many secrets; each row is authorized on its own in the service.
// POST /api/secrets/bulk
func (h *Handler) HandleBulk(w http.ResponseWriter, r *http.Request) {
	var req coresecrets.BulkRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	result, err := h.service.Bulk(r.Context(), callerID(r), req)
	if err != nil {
		h.respondServiceError(w, r, "bulk", err, ErrSecretBulkFailed)
		return
	}
	details := "updated=" + strconv.Itoa(len(result.Updated)) + " skipped=" + strconv.Itoa(len(result.Skipped))
	if req.Folder != nil {
		details += " folder=" + coresecrets.NormalizeFolderPath(*req.Folder)
	}
	if len(req.AddTags) > 0 {
		details += " add_tags=" + strings.Join(req.AddTags, ",")
	}
	if len(req.RemoveTags) > 0 {
		details += " remove_tags=" + strings.Join(req.RemoveTags, ",")
	}
	if len(result.Updated) > 0 {
		details += " ids=" + strings.Join(result.Updated, ",")
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "secrets_bulk_updated", EntityType: "secret", Details: details})
	for _, id := range result.Updated {
		h.auditMoveWidened(r, id, "", result.Widened[id])
	}
	response.OK(w, result)
}

// auditMoveWidened records, at warning, who gained access to a secret through a move a
// secrets.manage_global holder made; a move that widened nothing writes no row.
func (h *Handler) auditMoveWidened(r *http.Request, id, name string, gains []string) {
	if len(gains) == 0 {
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "secret_move_widened", Severity: "warning", EntityType: "secret", EntityID: id, EntityName: name,
		Details: "gains=" + strings.Join(gains, "; "),
	})
}
