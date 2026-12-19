// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler serves the migration routes.
type Handler struct {
	app *router.AppDeps
	svc *Service
}

// NewHandler builds the handler around a ready Service.
func NewHandler(app *router.AppDeps, svc *Service) *Handler {
	return &Handler{app: app, svc: svc}
}

// errorCodes maps each service refusal to its code and status.
var errorCodes = []struct {
	err    error
	code   i18n.MsgCode
	status int
}{
	{ErrInvalid, ErrEnvMigrateInvalid, http.StatusBadRequest},
	{ErrSameEnvironment, ErrEnvMigrateSameEnvironment, http.StatusBadRequest},
	{ErrSourceUnreachable, ErrEnvMigrateSourceUnreachable, http.StatusBadGateway},
	{ErrTargetUnreachable, ErrEnvMigrateTargetUnreachable, http.StatusBadGateway},
	{ErrBlocked, ErrEnvMigrateBlocked, http.StatusConflict},
	{ErrWrongState, ErrEnvMigrateWrongState, http.StatusConflict},
	{ErrBusy, ErrEnvMigrateBusy, http.StatusConflict},
	{ErrConfirm, ErrEnvMigrateConfirm, http.StatusBadRequest},
	{ErrConfirmName, ErrEnvMigrateConfirmName, http.StatusBadRequest},
	{ErrBackupUnavailable, ErrEnvMigrateBackupUnavailable, http.StatusServiceUnavailable},
	{ibc.ErrNoBackupKey, ErrEnvMigrateBackupKey, http.StatusBadRequest},
	{ibc.ErrPassphraseInvalid, ErrEnvMigrateBackupKey, http.StatusBadRequest},
	{ibc.ErrBackupFailed, ErrEnvMigrateBackupFailed, http.StatusInternalServerError},
	{ErrEnvNotFound, ErrEnvMigrateEnvNotFound, http.StatusNotFound},
	{ErrSourceRunning, ErrEnvMigrateSourceRunning, http.StatusConflict},
	{ErrRetireBlocked, ErrEnvMigrateRetireBlocked, http.StatusConflict},
	{ErrBothHostsAtRisk, ErrEnvMigrateBothHostsAtRisk, http.StatusConflict},
	{ErrSourceRemoved, ErrEnvMigrateSourceRemoved, http.StatusConflict},
	{ErrSourceGone, ErrEnvMigrateSourceGone, http.StatusConflict},
	{ErrOpBusy, ErrEnvMigrateOpBusy, http.StatusConflict},
	{ErrLockLost, ErrEnvMigrateLockLost, http.StatusConflict},
	{ErrDataRootMove, ErrEnvMigrateDataRootMove, http.StatusConflict},
	{ErrNotFound, ErrEnvMigrateNotFound, http.StatusNotFound},
}

// fail answers a service error with its code. A 403 carries no cause; every other answer carries the
// redacted cause, which names environments, stacks and volumes, never a secret value.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, fallback i18n.MsgCode, err error) {
	if errors.Is(err, ErrForbidden) {
		response.ForbiddenCode(w, r, ErrEnvMigrateForbidden)
		return
	}
	for _, m := range errorCodes {
		if errors.Is(err, m.err) {
			response.ErrCodeCause(w, r, m.status, m.code, err)
			return
		}
	}
	h.app.Logger.Error("environment migration failed", "op", op, "error", err)
	response.InternalErrorCause(w, r, fallback, err)
}

// user returns the authenticated actor, answering 401 when there is none.
func user(w http.ResponseWriter, r *http.Request) (Actor, bool) {
	u := auth.RequireAuth(r)
	if u == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return Actor{}, false
	}
	return Actor{ID: u.ID, Username: u.Username}, true
}

func (h *Handler) audit(r *http.Request, m *Migration, action, details string) {
	h.app.AuditLog.Log(r, audit.Entry{
		Action: action, Severity: "warning", EntityType: "env_migration", EntityID: m.ID,
		EntityName: m.Plan.SourceName + " -> " + m.Plan.TargetName, EnvironmentID: m.SourceEnv, Details: details,
	})
}

// HandlePlan builds a dry run and saves it as a planned migration.
// POST /envmigrate/plan
func (h *Handler) HandlePlan(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	var req PlanRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	m, err := h.svc.Plan(r.Context(), u, req)
	if err != nil {
		h.fail(w, r, "plan", ErrEnvMigratePlanFailed, err)
		return
	}
	h.audit(r, m, "envmigrate.planned", fmt.Sprintf(`{"stacks":%d,"containers":%d,"folders":%d,"mode":%q}`,
		len(m.Plan.Stacks), len(m.Plan.Containers), len(req.Folders), m.Mode))
	response.Created(w, m)
}

// HandleList lists migrations, optionally those touching ?env=.
// GET /envmigrate
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	list, err := h.svc.List(r.Context(), u, response.ParseEnvID(r))
	if err != nil {
		h.fail(w, r, "list", ErrEnvMigrateFailed, err)
		return
	}
	response.OK(w, list)
}

// HandleGet returns one migration with its items.
// GET /envmigrate/{id}
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	m, err := h.svc.Get(r.Context(), u, chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, "get", ErrEnvMigrateFailed, err)
		return
	}
	response.OK(w, m)
}

// HandleStart starts a planned migration.
// POST /envmigrate/{id}/start
func (h *Handler) HandleStart(w http.ResponseWriter, r *http.Request) {
	h.lifecycle(w, r, "envmigrate.started", func(ctx context.Context, u Actor, id string, _ ConfirmRequest) (*Migration, error) {
		return h.svc.Start(ctx, u, id)
	})
}

// HandlePause pauses a running migration after the group in flight.
// POST /envmigrate/{id}/pause
func (h *Handler) HandlePause(w http.ResponseWriter, r *http.Request) {
	h.lifecycle(w, r, "", func(ctx context.Context, u Actor, id string, _ ConfirmRequest) (*Migration, error) {
		return h.svc.Pause(ctx, u, id)
	})
}

// HandleResume resumes a paused migration.
// POST /envmigrate/{id}/resume
func (h *Handler) HandleResume(w http.ResponseWriter, r *http.Request) {
	h.lifecycle(w, r, "", func(ctx context.Context, u Actor, id string, _ ConfirmRequest) (*Migration, error) {
		return h.svc.Resume(ctx, u, id)
	})
}

// HandleCancel cancels a migration and rolls back everything it moved.
// POST /envmigrate/{id}/cancel
func (h *Handler) HandleCancel(w http.ResponseWriter, r *http.Request) {
	h.lifecycle(w, r, "envmigrate.cancelled", func(ctx context.Context, u Actor, id string, req ConfirmRequest) (*Migration, error) {
		return h.svc.Cancel(ctx, u, id, req.Confirm)
	})
}

// lifecycleStep is one lifecycle route's service call, given the request context.
type lifecycleStep func(ctx context.Context, u Actor, id string, req ConfirmRequest) (*Migration, error)

func (h *Handler) lifecycle(w http.ResponseWriter, r *http.Request, action string, fn lifecycleStep) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	var req ConfirmRequest
	if err := response.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	m, err := fn(r.Context(), u, chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, "lifecycle", ErrEnvMigrateFailed, err)
		return
	}
	if action != "" {
		h.audit(r, m, action, "")
	}
	response.OK(w, m)
}

// HandleRollbackItem rolls one moved stack or container back to the source.
// POST /envmigrate/{id}/items/{itemId}/rollback
func (h *Handler) HandleRollbackItem(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	var req ConfirmRequest
	if err := response.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	it, err := h.svc.RollbackItem(r.Context(), u, chi.URLParam(r, "id"), chi.URLParam(r, "itemId"), req.Confirm)
	if err != nil {
		h.fail(w, r, "rollback", ErrEnvMigrateRollbackFailed, err)
		return
	}
	response.OK(w, it)
}

// HandleCommitContainers removes the stopped source containers of everything that moved.
// POST /envmigrate/{id}/commit/containers
func (h *Handler) HandleCommitContainers(w http.ResponseWriter, r *http.Request) {
	h.commit(w, r, func(ctx context.Context, u Actor, id string, req ConfirmRequest) (CommitResult, error) {
		return h.svc.CommitContainers(ctx, u, id, req.Confirm)
	})
}

// HandleCommitVolumes removes the source volumes of everything that moved; it needs the typed name.
// POST /envmigrate/{id}/commit/volumes
func (h *Handler) HandleCommitVolumes(w http.ResponseWriter, r *http.Request) {
	h.commit(w, r, func(ctx context.Context, u Actor, id string, req ConfirmRequest) (CommitResult, error) {
		return h.svc.CommitVolumes(ctx, u, id, req.ConfirmName)
	})
}

// commitStep is one commit route's service call, given the request context. The service writes the
// audit row of every attempt, refused, incomplete or done.
type commitStep func(ctx context.Context, u Actor, id string, req ConfirmRequest) (CommitResult, error)

func (h *Handler) commit(w http.ResponseWriter, r *http.Request, fn commitStep) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	var req ConfirmRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	res, err := fn(r.Context(), u, chi.URLParam(r, "id"), req)
	if errors.Is(err, ErrCommitIncomplete) {
		// Each row's reason is on the migration's item too, which the page shows behind its error icon.
		response.ErrCodeCauseWithData(w, r, http.StatusConflict, ErrEnvMigrateCommitPartial, err, res)
		return
	}
	if err != nil {
		h.fail(w, r, "commit", ErrEnvMigrateFailed, err)
		return
	}
	response.OK(w, res)
}

// HandleRetireCheck answers whether the old environment may be merged into the new one now.
// POST /envmigrate/{id}/retire-check
func (h *Handler) HandleRetireCheck(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	if err := h.svc.RetireCheck(r.Context(), u, chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, "retire-check", ErrEnvMigrateRetireBlocked, err)
		return
	}
	response.OK(w, map[string]bool{"ready": true})
}

// HandleBackup takes the instance backup offered before the old environment is retired.
// POST /envmigrate/{id}/backup
func (h *Handler) HandleBackup(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	var req BackupRequest
	if err := response.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	b, err := h.svc.Backup(r.Context(), u, chi.URLParam(r, "id"), req.Passphrase)
	req.Passphrase = ""
	if err != nil {
		h.fail(w, r, "backup", ErrEnvMigrateBackupFailed, err)
		return
	}
	response.OK(w, b)
}

// HandleEvents streams the migration's progress as server-sent events, in the container move's shape.
// GET /envmigrate/{id}/events
func (h *Handler) HandleEvents(w http.ResponseWriter, r *http.Request) {
	u, ok := user(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := h.svc.Get(r.Context(), u, id); err != nil {
		h.fail(w, r, "events", ErrEnvMigrateFailed, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		response.InternalErrorCode(w, r, i18n.ErrInternalServer)
		return
	}
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.app.Logger.Warn("disabling write deadline failed", "error", err)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	events, stop := h.svc.Subscribe(id)
	defer stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case e, ok := <-events:
			if !ok {
				return
			}
			data, err := json.Marshal(e)
			if err != nil {
				h.app.Logger.Error("marshal migration event failed", "error", err)
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
