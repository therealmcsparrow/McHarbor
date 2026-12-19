// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

const (
	// permSecretsUse is the key the secrets module registers; this package may not import
	// that module, so it names the key.
	permSecretsUse rbac.Permission = "secrets.use"

	// envImportBodyLimit leaves room for JSON escaping around a 1 MiB text.
	envImportBodyLimit = 3 << 20
)

// EnvImportAudit is the audit detail of an import: counts and secret names, never values.
type EnvImportAudit struct {
	Mode      string   `json:"mode"`
	Added     int      `json:"added"`
	Changed   int      `json:"changed"`
	Unchanged int      `json:"unchanged"`
	Removed   int      `json:"removed"`
	Vaulted   []string `json:"vaulted"`
	Linked    []string `json:"linked"`
}

// readEnvImportRequest takes the import from a JSON body or a multipart upload (a "file"
// part plus an optional "options" JSON part). It answers the client itself on failure.
func readEnvImportRequest(w http.ResponseWriter, r *http.Request) (EnvImportRequest, bool) {
	var req EnvImportRequest
	r.Body = http.MaxBytesReader(w, r.Body, envImportBodyLimit)
	mt, _, mtErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mtErr != nil || mt != "multipart/form-data" {
		if err := response.DecodeBody(r, &req); err != nil {
			response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
			return req, false
		}
		return req, true
	}
	if err := r.ParseMultipartForm(envImportBodyLimit); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return req, false
	}
	if opts := r.FormValue("options"); opts != "" {
		if err := json.Unmarshal([]byte(opts), &req); err != nil {
			response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
			return req, false
		}
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		if req.Text != "" {
			return req, true
		}
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return req, false
	}
	defer func() { closeutil.Report(file.Close(), "env import upload") }()
	data, err := io.ReadAll(io.LimitReader(file, EnvImportMaxBytes+1))
	if err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return req, false
	}
	req.Text = string(data)
	return req, true
}

// envImportAuth works out what the caller may do with the vault in the stack's environment.
func (h *Handler) envImportAuth(ctx context.Context, user *auth.User, envID string) (EnvImportAuth, error) {
	if user.ID == "system" {
		return EnvImportAuth{Vault: true, Use: func(context.Context, string) (bool, error) { return true, nil }}, nil
	}
	use := func(c context.Context, env string) (bool, error) {
		return h.app.RBACService.HasPermissionUnlessDenied(c, user.ID, env, permSecretsUse)
	}
	manage, err := h.app.RBACService.HasPermissionUnlessDenied(ctx, user.ID, envID, rbac.PermSecretsManage)
	if err != nil {
		return EnvImportAuth{}, err
	}
	canUse, err := use(ctx, envID)
	if err != nil {
		return EnvImportAuth{}, err
	}
	return EnvImportAuth{Vault: manage && canUse, Use: use}, nil
}

// writeEnvImportError answers an import failure the client can act on and reports whether it did.
func writeEnvImportError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, ErrEnvImportTooLarge):
		response.BadRequestCode(w, r, ErrStackEnvImportTooLarge)
	case errors.Is(err, ErrEnvImportTooMany):
		response.BadRequestCode(w, r, ErrStackEnvImportTooMany)
	case errors.Is(err, ErrEnvImportInvalid):
		response.BadRequestCause(w, r, ErrStackEnvImportInvalid, err)
	case errors.Is(err, ErrEnvImportMode):
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
	case errors.Is(err, ErrEnvImportVaultInvalid):
		response.BadRequestCause(w, r, ErrStackEnvImportVaultBad, err)
	case errors.Is(err, ErrEnvImportVaultExists):
		response.ConflictCause(w, r, ErrStackEnvImportVaultExists, err)
	case errors.Is(err, ErrEnvImportVaultDiffers):
		response.ConflictCause(w, r, ErrStackEnvVaultDiffers, err)
	case errors.Is(err, ErrEnvImportVaultDenied):
		response.ForbiddenCode(w, r, ErrStackEnvImportVaultDenied)
	case errors.Is(err, ErrEnvImportSecretRef):
		response.ForbiddenCode(w, r, ErrStackEnvImportSecretRef)
	case errors.Is(err, ErrEnvImportStackNotFound):
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
	default:
		return false
	}
	return true
}

// HandlePreviewEnvImport parses pasted or uploaded .env text and returns the rows to review.
// POST /stacks/{name}/env-vars/import/preview
func (h *Handler) HandlePreviewEnvImport(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name := chi.URLParam(r, "name")
	req, ok := readEnvImportRequest(w, r)
	if !ok {
		return
	}
	envID, _, err := h.service.StackEnvironment(r.Context(), name)
	if err != nil {
		h.app.Logger.Error("failed to resolve the stack environment", "name", name, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	authz, err := h.envImportAuth(r.Context(), user, envID)
	if err != nil {
		h.app.Logger.Error("failed to check the vault permissions", "name", name, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	preview, err := h.service.PreviewEnvImport(r.Context(), name, req, authz)
	if err != nil {
		if writeEnvImportError(w, r, err) {
			return
		}
		h.app.Logger.Error("failed to preview the .env import", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackEnvVarsFailed, err)
		return
	}
	response.NoStore(w)
	response.OK(w, preview)
}

// HandleImportEnv applies a .env import to a managed stack.
// POST /stacks/{name}/env-vars/import
func (h *Handler) HandleImportEnv(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name := chi.URLParam(r, "name")
	if !h.guardSelfStack(w, r, name, "import_env_vars") {
		return
	}
	req, ok := readEnvImportRequest(w, r)
	if !ok {
		return
	}
	envID, _, err := h.service.StackEnvironment(r.Context(), name)
	if err != nil {
		h.app.Logger.Error("failed to resolve the stack environment", "name", name, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	authz, err := h.envImportAuth(r.Context(), user, envID)
	if err != nil {
		h.app.Logger.Error("failed to check the vault permissions", "name", name, "error", err)
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	result, err := h.service.ImportEnv(r.Context(), user.ID, name, req, authz)
	if err != nil {
		if writeEnvImportError(w, r, err) || writeProtectedError(w, r, err) {
			return
		}
		h.app.Logger.Error("failed to import env vars", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackEnvVarsFailed, err)
		return
	}

	details, merr := json.Marshal(EnvImportAudit{
		Mode: result.Mode, Added: result.Added, Changed: result.Changed, Unchanged: result.Unchanged,
		Removed: result.Removed, Vaulted: result.Vaulted, Linked: result.Linked,
	})
	if merr != nil {
		h.app.Logger.Error("encoding the env import audit detail failed", "name", name, "error", merr)
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        "stack.env_import",
		EntityType:    "stack",
		EntityName:    name,
		EnvironmentID: envID,
		Details:       string(details),
	})
	h.app.Logger.Info("stack env vars imported", "name", name, "user", user.Username, "added", result.Added, "changed", result.Changed, "vaulted", len(result.Vaulted))
	response.OK(w, result)
}
