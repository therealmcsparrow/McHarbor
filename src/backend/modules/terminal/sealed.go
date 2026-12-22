// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"errors"
	"net/http"
	"strings"

	"github.com/moby/moby/api/types/container"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// rootShellUser is the user a granted root shell runs as when no user was named; numeric, so an
// image without a root passwd entry still works.
const rootShellUser = "0:0"

// auditSealedRootShell is the row every root shell into a sealed container writes before its exec.
const auditSealedRootShell = "secret_mount_root_shell"

// shellUser picks the user a shell runs as. A plain container keeps requested exactly and ignores
// root. A sealed container runs as the unprivileged user, unless root or another user was asked and
// the caller holds secrets.mount.view plus a step-up window; that shell is audited first, failing
// closed. A false return means the request was answered.
func (h *Handler) shellUser(w http.ResponseWriter, r *http.Request, info container.InspectResponse, envID, requested string, root bool) (string, bool) {
	if len(coredocker.SealedMountDestinations(info)) == 0 {
		return requested, true
	}
	requested = strings.TrimSpace(requested)
	if !root && (requested == "" || requested == coredocker.UnprivilegedExecUser) {
		return coredocker.UnprivilegedExecUser, true
	}
	user := requested
	if user == "" {
		user = rootShellUser
	}
	details := "user=" + user
	if err := h.authorizeSealedRoot(r, envID); err != nil {
		h.auditShellSession(r, "shell.session.denied", "container", info.ID, "container shell", envID, "reason=sealed_root "+details)
		switch {
		case errors.Is(err, sealedsecrets.ErrSudoRequired):
			response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		case errors.Is(err, sealedsecrets.ErrForbidden):
			response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
		default:
			h.app.Logger.Error("terminal: authorising a root shell on a sealed container failed", "error", err, "container", info.ID, "env", envID)
			response.InternalErrorCause(w, r, i18n.ErrTerminalFailed, err)
		}
		return "", false
	}
	var uid, uname string
	if u := auth.UserFromContext(r.Context()); u != nil {
		uid, uname = u.ID, u.Username
	}
	if err := h.app.AuditLog.RecordContext(r.Context(), uid, uname, audit.Entry{
		Action: auditSealedRootShell, Severity: "warning", EntityType: "container", EntityID: info.ID,
		EntityName: strings.TrimPrefix(info.Name, "/"), EnvironmentID: envID, Details: "op=terminal " + details,
	}); err != nil {
		h.app.Logger.Error("terminal: writing the sealed root shell audit row failed", "error", err, "container", info.ID, "env", envID)
		response.InternalErrorCode(w, r, i18n.ErrTerminalFailed)
		return "", false
	}
	return user, true
}

// authorizeSealedRoot asks the sealed port for secrets.mount.view plus a step-up window; without
// the port it refuses, because nothing can vouch for the caller.
func (h *Handler) authorizeSealedRoot(r *http.Request, envID string) error {
	if h.sealed == nil {
		return sealedsecrets.ErrForbidden
	}
	return h.sealed.AuthorizeView(r, envID)
}
