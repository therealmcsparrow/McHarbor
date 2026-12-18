// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// EnvVaultAudit is the audit detail of a move to the vault: keys and secret names, never values.
type EnvVaultAudit struct {
	Keys    []string `json:"keys"`
	Vaulted []string `json:"vaulted"`
	Linked  []string `json:"linked"`
	Scope   string   `json:"scope"`
}

// VaultNudges is the body of GET /stacks/{name}/env-vars/vault-nudges.
type VaultNudges struct {
	Keys []string `json:"keys"`
}

// DismissNudgeRequest is the body of POST /stacks/{name}/env-vars/vault-nudges/dismiss.
type DismissNudgeRequest struct {
	Key string `json:"key"`
}

// HandleVaultEnvRows moves stored variables into the vault. The route needs stacks.manage on the
// stack; secrets.manage and secrets.use at the target scope are the .env import's own check.
// POST /stacks/{name}/env-vars/vault
func (h *Handler) HandleVaultEnvRows(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name := chi.URLParam(r, "name")
	if !h.guardSelfStack(w, r, name, "vault_env_vars") {
		return
	}
	var req EnvVaultRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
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
	result, err := h.service.VaultEnvRows(r.Context(), user.ID, name, req, authz)
	if err != nil {
		if writeEnvImportError(w, r, err) || writeProtectedError(w, r, err) {
			return
		}
		h.app.Logger.Error("failed to move env vars to the vault", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackEnvVarsFailed, err)
		return
	}
	details, merr := json.Marshal(EnvVaultAudit{Keys: result.Keys, Vaulted: result.Vaulted, Linked: result.Linked, Scope: result.VaultScope})
	if merr != nil {
		h.app.Logger.Error("encoding the env vault audit detail failed", "name", name, "error", merr)
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:        "stack.env_vaulted",
		EntityType:    "stack",
		EntityName:    name,
		EnvironmentID: envID,
		Details:       string(details),
	})
	response.OK(w, result)
}

// HandleVaultNudges lists the stored keys the env tab offers to move into the vault.
// GET /stacks/{name}/env-vars/vault-nudges
func (h *Handler) HandleVaultNudges(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	keys, err := h.service.VaultNudges(r.Context(), name, stackPinned(h.app))
	if err != nil {
		if writeEnvImportError(w, r, err) {
			return
		}
		h.app.Logger.Error("failed to list vault nudges", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackEnvVarsFailed, err)
		return
	}
	response.OK(w, VaultNudges{Keys: keys})
}

// HandleDismissVaultNudge records "not a secret" for one key at its current value.
// POST /stacks/{name}/env-vars/vault-nudges/dismiss
func (h *Handler) HandleDismissVaultNudge(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name := chi.URLParam(r, "name")
	if !h.guardSelfStack(w, r, name, "dismiss_vault_nudge") {
		return
	}
	var req DismissNudgeRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	req.Key = strings.TrimSpace(req.Key)
	if req.Key == "" {
		response.BadRequestCode(w, r, i18n.ErrInvalidBody)
		return
	}
	if err := h.service.DismissVaultNudge(r.Context(), user.ID, name, req.Key); err != nil {
		if writeEnvImportError(w, r, err) {
			return
		}
		h.app.Logger.Error("failed to dismiss a vault nudge", "name", name, "error", err)
		response.InternalErrorCause(w, r, ErrStackEnvVarsFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "stack.vault_nudge_dismissed",
		EntityType: "stack",
		EntityName: name,
		Details:    "key=" + req.Key,
	})
	response.OK(w, VaultNudges{Keys: []string{req.Key}})
}
