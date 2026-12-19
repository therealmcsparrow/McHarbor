// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Handler serves the leak scan routes.
type Handler struct {
	app     *router.AppDeps
	service *Service
	scanner *Scanner
	// background runs a "run now" scan past the request; a test replaces it to run inline.
	background func(func(context.Context))
}

// NewHandler builds the handler. narrow deps: the service and scanner are built in Mount from the
// specific dependencies they need; app supplies the logger, audit log and lifetime context.
func NewHandler(app *router.AppDeps, service *Service, scanner *Scanner) *Handler {
	return &Handler{app: app, service: service, scanner: scanner, background: func(fn func(context.Context)) {
		ctx := app.ContextOrBackground()
		// goroutine lifecycle: one scan, bounded by RunBudget and ended by the app context.
		go fn(ctx)
	}}
}

func callerID(r *http.Request) string {
	if user := auth.UserFromContext(r.Context()); user != nil {
		return user.ID
	}
	return ""
}

// HandleFindings lists the findings the caller may see.
func (h *Handler) HandleFindings(w http.ResponseWriter, r *http.Request) {
	page, perPage := response.ParsePagination(r)
	q := r.URL.Query()
	res, err := h.service.Findings(r.Context(), callerID(r), FindingFilter{
		EnvironmentID: q.Get("env"), Status: q.Get("status"), SecretID: q.Get("secretId"),
	}, page, perPage)
	if errors.Is(err, ErrStatusInvalid) {
		response.BadRequestCode(w, r, ErrLeakscanStatusInvalid)
		return
	}
	if err != nil {
		h.app.Logger.Error("leakscan: listing findings failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	response.Paginated(w, res.Items, int64(res.Total), page, perPage)
}

// HandleRuns lists recent runs.
func (h *Handler) HandleRuns(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	runs, err := h.service.Runs(r.Context(), limit)
	if err != nil {
		h.app.Logger.Error("leakscan: listing runs failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	response.OK(w, runs)
}

// HandleCoverage lists what the scan cannot see that the caller may view: weak values, values that
// did not open, and external references whose source never stores a copy.
func (h *Handler) HandleCoverage(w http.ResponseWriter, r *http.Request) {
	cov, err := h.service.Coverage(r.Context(), callerID(r))
	if err != nil {
		h.app.Logger.Error("leakscan: listing coverage failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	response.OK(w, cov)
}

// HandleSettings returns the schedule and the source settings.
func (h *Handler) HandleSettings(w http.ResponseWriter, r *http.Request) {
	s, err := h.service.ReadSettings(r.Context())
	if err != nil {
		h.app.Logger.Error("leakscan: reading settings failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	response.OK(w, s)
}

// RunStarted is the answer to "run now": the run's id, to follow in the history. Queued is true
// when this node is not the one that runs scans: the elected node picks the run up within seconds.
type RunStarted struct {
	RunID  string `json:"runId"`
	Queued bool   `json:"queued"`
}

// HandleRun queues a scan for the elected node. On that node it starts in the background at once;
// a run already in progress keeps the new one queued until it ends, so runs never overlap.
func (h *Handler) HandleRun(w http.ResponseWriter, r *http.Request) {
	uid := callerID(r)
	id, err := h.scanner.Request(r.Context(), "manual", uid)
	if err != nil {
		h.app.Logger.Error("leakscan: queueing a run failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "leakscan.run_started", Severity: "info", EntityType: "leakscan_run", EntityID: id, Details: "trigger=manual"})
	leader := h.scanner.IsLeader(r.Context())
	if leader {
		h.background(func(ctx context.Context) { h.scanner.Drain(ctx) })
	}
	response.OK(w, RunStarted{RunID: id, Queued: !leader})
}

// SourcesInput replaces the source settings.
type SourcesInput struct {
	Sources []SourceSetting `json:"sources"`
}

// HandleSources replaces the source settings.
func (h *Handler) HandleSources(w http.ResponseWriter, r *http.Request) {
	var in SourcesInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, ErrLeakscanSourceInvalid, err)
		return
	}
	if err := h.service.SaveSources(r.Context(), in.Sources); err != nil {
		if errors.Is(err, ErrSourceInvalid) {
			response.BadRequestCode(w, r, ErrLeakscanSourceInvalid)
			return
		}
		h.app.Logger.Error("leakscan: saving sources failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "leakscan.sources_updated", Severity: "info", EntityType: "leakscan", EntityID: "sources",
		Details: "rows=" + strconv.Itoa(len(in.Sources))})
	response.OKMsg(w, r, MsgLeakscanSaved)
}

// ScheduleInput sets the run schedule.
type ScheduleInput struct {
	Cron string `json:"cron"`
}

// HandleSchedule stores the run schedule.
func (h *Handler) HandleSchedule(w http.ResponseWriter, r *http.Request) {
	var in ScheduleInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, ErrLeakscanCronInvalid, err)
		return
	}
	if err := h.service.SaveSchedule(r.Context(), in.Cron); err != nil {
		if errors.Is(err, ErrCronInvalid) {
			response.BadRequestCode(w, r, ErrLeakscanCronInvalid)
			return
		}
		h.app.Logger.Error("leakscan: saving the schedule failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: "leakscan.schedule_updated", Severity: "info", EntityType: "leakscan", EntityID: "schedule", Details: "cron=" + in.Cron})
	response.OKMsg(w, r, MsgLeakscanSaved)
}

// AcknowledgeInput is the reason a finding is accepted.
type AcknowledgeInput struct {
	Reason string `json:"reason"`
}

// HandleAcknowledge accepts one finding with a reason, audited at warning.
func (h *Handler) HandleAcknowledge(w http.ResponseWriter, r *http.Request) {
	var in AcknowledgeInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, ErrLeakscanReasonRequired, err)
		return
	}
	f, err := h.service.Acknowledge(r.Context(), callerID(r), chi.URLParam(r, "id"), in.Reason)
	switch {
	case errors.Is(err, ErrReasonRequired):
		response.BadRequestCode(w, r, ErrLeakscanReasonRequired)
		return
	case errors.Is(err, ErrFindingNotFound), errors.Is(err, coresecrets.ErrNotFound):
		response.NotFoundCode(w, r, ErrLeakscanFindingNotFound)
		return
	case err != nil:
		h.app.Logger.Error("leakscan: acknowledging a finding failed", "error", err)
		response.InternalErrorCause(w, r, ErrLeakscanFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "leakscan.finding_acknowledged", Severity: "warning", EntityType: "leak_finding", EntityID: f.ID,
		EntityName: f.SecretName, EnvironmentID: f.EnvironmentID,
		Details: "secret=" + f.SecretName + " kind=" + f.Kind + " resource=" + f.ResourceName + " reason=" + f.AckReason,
	})
	response.OKMsg(w, r, MsgLeakscanAcknowledged)
}
