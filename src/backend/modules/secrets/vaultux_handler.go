// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Reveal paths recorded in the reveal audit row.
const (
	revealPathElevation = "elevation"
	revealPathSolo      = "solo"
)

// revealPath decides which authority let the caller through the reveal gate. secrets.reveal
// (an approved elevation) is the normal path. secrets.manage_global reaches the handler too, and
// is honoured only while solo reveal is on and never through an API key. On a refusal it has
// already written the response and the denial audit row.
func (h *Handler) revealPath(w http.ResponseWriter, r *http.Request, sec *coresecrets.Secret) (string, bool) {
	elevated, err := h.allowed(r, response.ParseEnvID(r), rbac.PermSecretsReveal)
	if err != nil {
		h.respondServiceError(w, r, "reveal gate", err, ErrSecretRevealFailed)
		return "", false
	}
	if elevated {
		return revealPathElevation, true
	}
	denied := func(reason string, code i18n.MsgCode) (string, bool) {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "reveal_secret_denied",
			Severity:   "warning",
			EntityType: "secret",
			EntityID:   sec.ID,
			EntityName: sec.Name,
			Details:    "reason=" + reason,
		})
		response.ForbiddenCode(w, r, code)
		return "", false
	}
	if rbac.APIKeyFromContext(r.Context()) != nil {
		return denied("api_key", i18n.ErrRBACPermissionDenied)
	}
	admin, err := h.allowed(r, "", rbac.PermSecretsManageGlobal)
	if err != nil {
		h.respondServiceError(w, r, "reveal gate", err, ErrSecretRevealFailed)
		return "", false
	}
	if !admin {
		return denied("no_permission", i18n.ErrRBACPermissionDenied)
	}
	settings, err := h.settings.Load(r.Context())
	if err != nil {
		h.respondServiceError(w, r, "reveal gate", err, ErrSecretRevealFailed)
		return "", false
	}
	if !settings.SoloReveal {
		return denied("solo_off", ErrSecretSoloRevealOff)
	}
	return revealPathSolo, true
}

// HandleGetSettings returns the vault settings.
// GET /api/secrets/settings
func (h *Handler) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.settings.Load(r.Context())
	if err != nil {
		h.respondServiceError(w, r, "settings", err, ErrSecretSettingsFailed)
		return
	}
	response.OK(w, settings)
}

// HandlePutSettings changes the vault settings. The route needs secrets.manage_global held
// installation-wide; turning solo reveal on also needs a live sudo window. Every change is
// audited at warning and told to every administrator.
// PUT /api/secrets/settings
func (h *Handler) HandlePutSettings(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	var req VaultSettings
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	// Turning solo reveal on removes the second person from a reveal, so it needs the step-up
	// window. Turning it off only tightens the vault and stays possible without one, which is
	// what lets an API-key client (the CLI) switch it off during an incident.
	if req.SoloReveal {
		if err := h.checkSudo(r); err != nil {
			response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
			return
		}
	}
	before, err := h.settings.Load(r.Context())
	if err != nil {
		h.respondServiceError(w, r, "settings", err, ErrSecretSettingsFailed)
		return
	}
	if err := h.settings.SetSoloReveal(r.Context(), req.SoloReveal); err != nil {
		h.respondServiceError(w, r, "settings", err, ErrSecretSettingsFailed)
		return
	}
	if before.SoloReveal != req.SoloReveal {
		state := "off"
		if req.SoloReveal {
			state = "on"
		}
		h.app.AuditLog.Log(r, audit.Entry{
			Action:     "secrets.solo_reveal_changed",
			Severity:   "warning",
			EntityType: "secret_settings",
			EntityID:   soloRevealKey,
			Details:    "solo_reveal=" + state,
		})
		if err := h.settings.NotifySoloRevealChanged(r.Context(), user.Username, req.SoloReveal); err != nil {
			h.app.Logger.Warn("secrets: notifying administrators of a solo-reveal change failed", "error", err)
		}
	}
	response.OK(w, req)
}

// usageViewPermission is the environment-level view key a caller needs on the resource before the
// usage route names the secrets it uses. A stack is checked separately, per stack. Module and
// credential-link references have no view key of their own here, so secrets.view (the route gate)
// is the whole check for them.
func usageViewPermission(resourceType string) (rbac.Permission, bool) {
	switch resourceType {
	case "container":
		return rbac.PermContainersView, true
	case "workflow":
		return rbac.PermWorkflowsView, true
	}
	return "", false
}

// HandleUsage lists the secrets one resource uses: names, fields and staleness, never values.
// GET /api/secrets/usage?resourceType=&resourceId=&env=
func (h *Handler) HandleUsage(w http.ResponseWriter, r *http.Request) {
	resourceType := strings.TrimSpace(r.URL.Query().Get("resourceType"))
	resourceID := strings.TrimSpace(r.URL.Query().Get("resourceId"))
	if !coresecrets.ValidUsageResourceType(resourceType) || resourceID == "" || len(resourceID) > 256 {
		response.BadRequestCode(w, r, ErrSecretUsageInvalid)
		return
	}
	envID := response.ParseEnvID(r)
	var allowed, checked bool
	var err error
	if resourceType == "stack" {
		checked = true
		allowed, err = h.allowedOnStack(r, envID, resourceID, rbac.PermStacksView)
	} else if perm, ok := usageViewPermission(resourceType); ok {
		checked = true
		allowed, err = h.allowed(r, envID, perm)
	}
	if checked {
		if err != nil {
			h.respondServiceError(w, r, "usage", err, ErrSecretUsageFailed)
			return
		}
		if !allowed {
			response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
			return
		}
	}
	usage, err := h.service.UsageOf(r.Context(), resourceType, resourceID, envID)
	if err != nil {
		h.respondServiceError(w, r, "usage", err, ErrSecretUsageFailed)
		return
	}
	visible, err := h.service.VisibleUsage(r.Context(), callerID(r), usage)
	if err != nil {
		h.respondServiceError(w, r, "usage", err, ErrSecretUsageFailed)
		return
	}
	response.OK(w, visible)
}
