// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// AuditActionChanged is the audit action of a committed root or grace change.
const AuditActionChanged = "environment.data_root.changed"

// Handler serves /data-root.
type Handler struct {
	app *router.AppDeps
	svc *Service
	// sudo replaces the step-up window check in tests; nil reads the session's window.
	sudo func(r *http.Request) bool
}

// NewHandler builds the handler over svc.
func NewHandler(app *router.AppDeps, svc *Service) *Handler {
	return &Handler{app: app, svc: svc}
}

// fail maps a service error to an i18n response; the real error is logged, never returned raw.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, op string, err error, fallback i18n.MsgCode) {
	var refusal *Refusal
	if errors.As(err, &refusal) {
		if refusal.Cause != nil {
			h.app.Logger.Warn("dataroot: "+op+" refused", "env", chi.URLParam(r, "envId"), "code", refusal.Code, "error", refusal.Cause)
		}
		switch {
		case refusal.Data != nil:
			response.ErrCodeWithData(w, r, refusal.Status, refusal.Code, refusal.Data)
		case refusal.Cause != nil && refusal.Status != http.StatusForbidden && refusal.Status != http.StatusUnauthorized:
			response.ErrCodeCause(w, r, refusal.Status, refusal.Code, refusal.Cause)
		default:
			response.ErrCode(w, r, refusal.Status, refusal.Code)
		}
		return
	}
	h.app.Logger.Error("dataroot: "+op+" failed", "env", chi.URLParam(r, "envId"), "error", err)
	response.InternalErrorCause(w, r, fallback, err)
}

// HandleGet returns the environment's root, grace, suggestion and applied state.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	out, err := h.svc.Settings(r.Context(), chi.URLParam(r, "envId"))
	if err != nil {
		h.fail(w, r, "get", err, ErrDataRootLoadFailed)
		return
	}
	response.OK(w, out)
}

// HandlePut sets or clears the root after the host validated it, and audits the change at
// warning severity with the old and new value.
func (h *Handler) HandlePut(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in SettingsUpdate
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	envID := chi.URLParam(r, "envId")
	out, change, err := h.svc.Set(r.Context(), envID, in)
	if err != nil {
		h.fail(w, r, "set", err, ErrDataRootSaveFailed)
		return
	}
	if change.Changed && h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, audit.Entry{
			Action:        AuditActionChanged,
			Severity:      "warning",
			EntityType:    "environment",
			EntityID:      envID,
			EnvironmentID: envID,
			StateBefore:   auditState(change.Before),
			StateAfter:    auditState(change.After),
			ChangedKeys:   changedKeys(change),
		})
	}
	response.OK(w, out)
}

// HandleValidate runs the validation list on the host and returns every finding; nothing is stored.
func (h *Handler) HandleValidate(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in Candidate
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	out, err := h.svc.Validate(r.Context(), chi.URLParam(r, "envId"), in.DataRoot)
	if err != nil {
		h.fail(w, r, "validate", err, ErrDataRootAgentFailed)
		return
	}
	response.OK(w, out)
}

// HandleBrowse lists the sub-folders of ?path= on the environment's host for a path picker; an
// empty path opens the data root, or "/" when none is set. It reads names only, so nothing is audited.
func (h *Handler) HandleBrowse(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	out, err := h.svc.Browse(r.Context(), chi.URLParam(r, "envId"), r.URL.Query().Get("path"))
	if err != nil {
		h.fail(w, r, "browse", err, ErrDataRootBrowseFailed)
		return
	}
	response.OK(w, out)
}

// HandleMovePlan measures what moving the environment's workloads to a new root would take. It
// changes nothing, so like validate it leaves the audit to the fallback middleware.
func (h *Handler) HandleMovePlan(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in MovePlanInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if len(in.Items) > maxPlanSelections {
		response.BadRequestCode(w, r, ErrDataRootNotMovable)
		return
	}
	out, err := h.svc.MovePlan(r.Context(), chi.URLParam(r, "envId"), in)
	if err != nil {
		h.fail(w, r, "move plan", err, ErrDataRootPlanFailed)
		return
	}
	response.OK(w, out)
}

// maxPlanSelections matches the agent's 1000-item plan limit.
const maxPlanSelections = 1000

// auditState is the old or new value of a change as the audit row stores it.
func auditState(s Settings) string {
	b, err := json.Marshal(struct {
		DataRoot   string `json:"dataRoot"`
		GraceHours int    `json:"graceHours"`
	}{s.DataRoot, s.GraceHours})
	if err != nil {
		return ""
	}
	return string(b)
}

func changedKeys(c Change) string {
	var keys []string
	if c.Before.DataRoot != c.After.DataRoot {
		keys = append(keys, "dataRoot")
	}
	if c.Before.GraceHours != c.After.GraceHours {
		keys = append(keys, "graceHours")
	}
	return strings.Join(keys, ",")
}

// sudoWindow reports whether r's session holds a live step-up window for the move scope. Without
// an auth service or a session cookie there is no window, so the move fails closed. An API-key call
// holds none whatever cookie rides beside the key: that cookie could be anybody's session.
func (h *Handler) sudoWindow(r *http.Request) bool {
	if rbac.APIKeyFromContext(r.Context()) != nil {
		return false
	}
	if h.sudo != nil {
		return h.sudo(r)
	}
	if h.app.AuthService == nil {
		return false
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	ok, err := h.app.AuthService.HasSudoWindow(r.Context(), cookie.Value, dr.SudoScopeMove)
	if err != nil {
		h.app.Logger.Error("dataroot: checking the step-up window", "error", err)
		return false
	}
	return ok
}

func actorOf(r *http.Request) Actor {
	a := Actor{}
	if u := auth.RequireAuth(r); u != nil {
		a.UserID, a.Username = u.ID, u.Username
	}
	ok, err := selfguard.Attended(r.Context())
	a.HostSelf = err == nil && ok
	return a
}

func (h *Handler) audit(r *http.Request, e audit.Entry) {
	if h.app.AuditLog != nil {
		h.app.AuditLog.Log(r, e)
	}
}

// HandleStartMove starts a move after the step-up check: the root is committed at once and the
// ticked workloads move one at a time in the background. Audited once for the move and once per
// workload. From an API key the call is parked for approval instead (stepUp), and its one approved
// replay runs here.
func (h *Handler) HandleStartMove(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	body, err := readBody(r)
	if err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	var in MoveStartInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if !h.stepUp(w, r, body, in.ToRoot) {
		return
	}
	envID := chi.URLParam(r, "envId")
	m, items, err := h.svc.StartMove(r.Context(), envID, in, actorOf(r))
	if err != nil {
		h.fail(w, r, "start move", err, ErrDataRootMoveStartFailed)
		return
	}
	h.audit(r, audit.Entry{
		Action: AuditActionMoveStarted, Severity: "warning", EntityType: "environment", EntityID: envID, EnvironmentID: envID,
		StateBefore: m.FromRoot, StateAfter: m.ToRoot,
		Details: fmt.Sprintf("move=%s workloads=%d grace_hours=%d", m.ID, len(items), m.GraceHours),
	})
	for _, it := range items {
		h.audit(r, audit.Entry{
			Action: AuditActionMoveWorkload, Severity: "warning", EntityType: "environment", EntityID: envID,
			EntityName: it.Name, EnvironmentID: envID,
			Details: fmt.Sprintf("move=%s item=%s kind=%s ref=%s from=%s to=%s", m.ID, it.ID, it.Kind, it.Ref, it.OldPath, it.NewPath),
		})
	}
	writeAccepted(w, MoveStarted{ID: m.ID})
}

// writeAccepted answers 202 with the standard envelope; the move runs on after the response.
func writeAccepted(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	if err := json.NewEncoder(w).Encode(response.APIResponse{Success: true, Data: data, Version: response.EnvelopeVersion}); err != nil {
		slog.Debug("dataroot: writing the 202 body failed", "error", err)
	}
}

// HandleListMoves returns one page (page, per_page) of the environment's moves, newest first,
// each with its items; X-Total-Count carries the total.
func (h *Handler) HandleListMoves(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	page, perPage := response.ParsePagination(r)
	out, total, err := h.svc.Moves(r.Context(), chi.URLParam(r, "envId"), page, perPage, i18n.FromContext(r.Context()))
	if err != nil {
		h.fail(w, r, "list moves", err, ErrDataRootMoveLoadFailed)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	response.OK(w, out)
}

// HandleGetMove returns one move with its items.
func (h *Handler) HandleGetMove(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	out, err := h.svc.MoveDetail(r.Context(), chi.URLParam(r, "envId"), chi.URLParam(r, "moveId"), i18n.FromContext(r.Context()))
	if err != nil {
		h.fail(w, r, "get move", err, ErrDataRootMoveLoadFailed)
		return
	}
	response.OK(w, out)
}

// HandleKeepItem cancels an old copy's scheduled delete; audited at info severity.
func (h *Handler) HandleKeepItem(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	envID, moveID := chi.URLParam(r, "envId"), chi.URLParam(r, "moveId")
	it, err := h.svc.KeepItem(r.Context(), envID, moveID, chi.URLParam(r, "itemId"))
	if err != nil {
		h.fail(w, r, "keep old copy", err, ErrDataRootKeepFailed)
		return
	}
	h.audit(r, audit.Entry{
		Action: AuditActionOldCopyKept, Severity: "info", EntityType: "environment", EntityID: envID,
		EntityName: it.Name, EnvironmentID: envID,
		Details: fmt.Sprintf("move=%s item=%s path=%s reason=%s", moveID, it.ID, it.OldPath, ItemReasonKeptByOperator),
	})
	response.OK(w, it.View(i18n.FromContext(r.Context())))
}

// HandleDeleteItemNow starts deleting an old copy after the step-up check (from an API key, parked
// for approval instead) and answers 202 with the item; the gates, the backup and the delete run in the background, where the service writes the
// warning audit row before the files go and a failing gate keeps the copy with its reason.
func (h *Handler) HandleDeleteItemNow(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	if !h.stepUp(w, r, nil, chi.URLParam(r, "itemId")) {
		return
	}
	it, err := h.svc.DeleteItemNow(r.Context(), chi.URLParam(r, "envId"), chi.URLParam(r, "moveId"), chi.URLParam(r, "itemId"), actorOf(r))
	if err != nil {
		h.fail(w, r, "delete old copy", err, ErrDataRootDeleteFailed)
		return
	}
	writeAccepted(w, it.View(i18n.FromContext(r.Context())))
}

// HandleOldCopies returns one page (page, per_page) of the environment's old copies across every
// move, newest move first; X-Total-Count carries the total.
func (h *Handler) HandleOldCopies(w http.ResponseWriter, r *http.Request) {
	if auth.RequireAuth(r) == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	page, perPage := response.ParsePagination(r)
	out, total, err := h.svc.OldCopies(r.Context(), chi.URLParam(r, "envId"), page, perPage, i18n.FromContext(r.Context()))
	if err != nil {
		h.fail(w, r, "list old copies", err, ErrDataRootMoveLoadFailed)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	response.OK(w, out)
}
