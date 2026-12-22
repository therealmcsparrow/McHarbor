// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// rootExecUser is the user a granted root exec runs as when no user was named; numeric, so an image
// without a root passwd entry still works.
const rootExecUser = "0:0"

// auditSealedRootShell is the row every root exec into a sealed container writes before it starts.
const auditSealedRootShell = "secret_mount_root_shell"

// isSealedContainer reports whether info mounts a sealed secret volume. Docker cannot hide one mount
// from an exec, so such a container is protected by the exec user instead.
func isSealedContainer(info container.InspectResponse) bool {
	return len(docker.SealedMountDestinations(info)) > 0
}

// sealedExecUser picks the user an exec runs as. A plain container keeps requested exactly; a sealed
// one runs as the unprivileged user unless the handler granted root, then as requested or 0:0.
func sealedExecUser(info container.InspectResponse, requested string, granted bool) string {
	if !isSealedContainer(info) {
		return requested
	}
	if !granted {
		return docker.UnprivilegedExecUser
	}
	if requested == "" {
		return rootExecUser
	}
	return requested
}

// wantsPrivilegedExec reports whether a request on a sealed container asks for any user but the
// unprivileged one, which needs the root-shell gate.
func wantsPrivilegedExec(info container.InspectResponse, requested string) bool {
	requested = strings.TrimSpace(requested)
	return isSealedContainer(info) && requested != "" && requested != docker.UnprivilegedExecUser
}

// backgroundExecUser inspects id and returns the user a McHarbor-initiated exec runs as (the image's
// own on a plain container, the unprivileged user on a sealed one) and the inspected container id.
// The exec must target that id: by name, a container swapped in after the inspect would get it.
func backgroundExecUser(ctx context.Context, cli *client.Client, id string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return "", "", fmt.Errorf("inspecting container %s before an exec: %w", id, err)
	}
	return sealedExecUser(res.Container, "", false), inspectedID(res.Container, id), nil
}

// inspectedID is the id an inspect answered with, or ref when the daemon gave none.
func inspectedID(info container.InspectResponse, ref string) string {
	if info.ID != "" {
		return info.ID
	}
	return ref
}

// gateSealedExecUser lets a one-shot exec name another user on a sealed container only through the
// root gate, and marks req granted when it passes. A plain container is left exactly as asked.
func (h *Handler) gateSealedExecUser(w http.ResponseWriter, r *http.Request, envID, id string, req *ExecRequest) bool {
	info, err := h.svc.Inspect(r.Context(), envID, id)
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			response.NotFoundCode(w, r, i18n.ErrContainerNotFound)
			return false
		}
		h.app.Logger.Error("inspecting a container before an exec failed", "env", envID, "id", id, "error", err)
		response.InternalErrorCause(w, r, ErrContainerExecFailed, err)
		return false
	}
	if !wantsPrivilegedExec(info, req.User) {
		return true
	}
	if !h.authorizeSealedRoot(w, r, envID, info, "op=exec user="+req.User) {
		return false
	}
	req.rootGranted = true
	return true
}

// authorizeSealedRoot answers the request itself unless the caller holds secrets.mount.view and a
// step-up window through the sealed port, then writes the secret_mount_root_shell row, failing
// closed. A missing port refuses, because nothing can vouch for the caller.
func (h *Handler) authorizeSealedRoot(w http.ResponseWriter, r *http.Request, envID string, info container.InspectResponse, details string) bool {
	if err := authorizeSealedView(r, envID); err != nil {
		h.logContainerAuditSeverity(r, envID, auditSealedRootShell+"_denied", info.ID, "warning", details)
		switch {
		case errors.Is(err, sealedsecrets.ErrSudoRequired):
			response.ForbiddenCode(w, r, i18n.ErrSudoRequired)
		case errors.Is(err, sealedsecrets.ErrForbidden):
			response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
		default:
			h.app.Logger.Error("authorising a root exec on a sealed container failed", "env", envID, "id", info.ID, "error", err)
			response.InternalErrorCause(w, r, ErrContainerExecFailed, err)
		}
		return false
	}
	if err := h.recordSealedAccess(r, audit.Entry{
		Action: auditSealedRootShell, Severity: "warning", EntityType: "container", EntityID: info.ID,
		EntityName: strings.TrimPrefix(info.Name, "/"), EnvironmentID: envID, Details: details,
	}); err != nil {
		h.app.Logger.Error("writing the sealed root exec audit row failed", "env", envID, "id", info.ID, "error", err)
		response.InternalErrorCode(w, r, ErrContainerExecFailed)
		return false
	}
	return true
}

// authorizeSealedView asks the sealed port for secrets.mount.view plus a step-up window; without the
// port it refuses, because nothing can vouch for the caller.
func authorizeSealedView(r *http.Request, envID string) error {
	p := sealedPort.Load()
	if p == nil {
		return sealedsecrets.ErrForbidden
	}
	if err := (*p).AuthorizeView(r, envID); err != nil {
		return fmt.Errorf("authorising a sealed access on %s: %w", envID, err)
	}
	return nil
}

// recordSealedAccess writes e as the caller and returns the failure, so a sealed access never
// happens without its row; AuditLog.Log would only log a failed write.
func (h *Handler) recordSealedAccess(r *http.Request, e audit.Entry) error {
	var uid, uname string
	if user := auth.UserFromContext(r.Context()); user != nil {
		uid, uname = user.ID, user.Username
	}
	if err := h.app.AuditLog.RecordContext(r.Context(), uid, uname, e); err != nil {
		return fmt.Errorf("recording %s: %w", e.Action, err)
	}
	return nil
}
