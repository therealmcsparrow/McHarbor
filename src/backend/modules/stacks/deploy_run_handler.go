// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// outputOffset reads where a reader resumes: the EventSource's Last-Event-ID on a reconnect,
// else ?offset=, else the start. A value that is not a number starts at the beginning.
func outputOffset(r *http.Request) int64 {
	raw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if raw == "" {
		raw = r.URL.Query().Get("offset")
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// HandleDeployOutput returns one chunk of a deploy's live output from ?offset=, for a client that
// polls instead of following the stream.
// GET /stacks/{name}/deploys/{deployId}/output
func (h *Handler) HandleDeployOutput(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name, id := chi.URLParam(r, "name"), chi.URLParam(r, "deployId")
	chunk, found, err := h.service.DeployOutput(r.Context(), name, id, outputOffset(r))
	switch {
	case err != nil:
		h.app.Logger.Error("stacks: reading deploy output failed", "name", name, "deploy", id, "error", err)
		response.InternalErrorCause(w, r, ErrStackHooksFailed, err)
	case !found:
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
	case chunk == nil:
		response.NotFoundCode(w, r, ErrStackDeployOutputGone)
	default:
		response.OK(w, chunk)
	}
}

// HandleDeployOutputStream follows a deploy's live output as server-sent events. Each output
// event carries its next offset as the event id, so a reconnecting EventSource resumes where it
// stopped; an end event follows once the deploy has ended and everything was sent.
// GET /stacks/{name}/deploys/{deployId}/output/stream
func (h *Handler) HandleDeployOutputStream(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name, id := chi.URLParam(r, "name"), chi.URLParam(r, "deployId")
	flusher, ok := w.(http.Flusher)
	if !ok {
		response.InternalErrorCode(w, r, i18n.ErrInternalServer)
		return
	}
	started := false
	start := func() {
		if started {
			return
		}
		started = true
		rc := http.NewResponseController(w)
		if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			h.app.Logger.Warn("disabling write deadline failed", "error", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
	}
	emit := func(c DeployOutputChunk) error {
		start()
		data, err := json.Marshal(c)
		if err != nil {
			return fmt.Errorf("encoding deploy output: %w", err)
		}
		event := "output"
		if c.Done {
			event = "end"
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", c.Next, event, data); err != nil {
			return fmt.Errorf("writing deploy output: %w", err)
		}
		flusher.Flush()
		return nil
	}
	idle := func() error {
		if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
			return fmt.Errorf("writing keepalive: %w", err)
		}
		flusher.Flush()
		return nil
	}
	found, held, err := h.service.StreamDeployOutput(r.Context(), name, id, outputOffset(r), emit, idle)
	switch {
	case started:
		if err != nil {
			h.app.Logger.Debug("stacks: deploy output stream ended", "name", name, "deploy", id, "error", err)
		}
	case err != nil:
		h.app.Logger.Error("stacks: following deploy output failed", "name", name, "deploy", id, "error", err)
		response.InternalErrorCause(w, r, ErrStackHooksFailed, err)
	case !found:
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
	case !held:
		response.NotFoundCode(w, r, ErrStackDeployOutputGone)
	}
}

// HandleCancelDeploy cancels a running deploy of the stack: compose is stopped (its process group
// on this host, or through compose_cancel on an agent) and the deploy ends as cancelled. The
// route needs stacks.manage on the stack, the key that starts a deploy, and the cancel is audited.
// POST /stacks/{name}/deploys/{deployId}/cancel
func (h *Handler) HandleCancelDeploy(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	name, id := chi.URLParam(r, "name"), chi.URLParam(r, "deployId")
	state, found, err := h.service.CancelDeploy(r.Context(), name, id, user.Username)
	switch {
	case errors.Is(err, ErrDeployNotRunning):
		response.ConflictCode(w, r, ErrStackDeployNotRunning)
		return
	case err != nil:
		h.app.Logger.Error("stacks: cancelling a deploy failed", "name", name, "deploy", id, "error", err)
		response.InternalErrorCause(w, r, ErrStackDeployFailed, err)
		return
	case !found:
		response.NotFoundCode(w, r, ErrCodeStackNotFound)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "deploy_cancel",
		EntityType: "stack",
		EntityName: name,
		Details:    "deploy=" + id + " status=" + state.Status,
		Severity:   "warning",
	})
	h.app.Logger.Info("stack deploy cancelled", "name", name, "deploy", id, "user", user.Username)
	writeEnvelope(w, http.StatusOK, response.APIResponse{
		Success: true, Message: i18n.T(i18n.FromContext(r.Context()), MsgStackDeployCancelRequested),
		Code: string(MsgStackDeployCancelRequested), Data: state, RequestID: requestid.From(r.Context()),
	})
}
