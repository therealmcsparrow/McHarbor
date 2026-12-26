// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// slaRange reads the allowance window: whole UTC days through ?days=, or a report's own
// period through ?from= and ?to=.
func (h *Handler) slaRange(r *http.Request) (time.Time, time.Time, error) {
	q := r.URL.Query()
	if q.Get("from") != "" || q.Get("to") != "" {
		return parseWindow(r, h.svc.now(), defaultSLADays*24*time.Hour)
	}
	days := defaultSLADays
	if raw := q.Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 366 {
			return time.Time{}, time.Time{}, errWindow
		}
		days = n
	}
	from, to := slaWindow(days, h.svc.now())
	return from, to, nil
}

// HandleSLA serves GET /api/availability/sla: every live subject the caller may read against
// its targets, the one closest to breaking its promise first.
func (h *Handler) HandleSLA(w http.ResponseWriter, r *http.Request) {
	envID, types, ok := h.readableTypes(w, r)
	if !ok {
		return
	}
	from, to, err := h.slaRange(r)
	if err != nil {
		response.BadRequestCode(w, r, ErrAvailabilityWindow)
		return
	}
	all, err := h.svc.SLA(r.Context(), envID, types, r.URL.Query().Get("subject_id"), from, to)
	if err != nil {
		h.logger.Error("availability: SLA read failed", "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityReadFailed, err)
		return
	}
	page, perPage := response.ParsePagination(r)
	perPage = min(perPage, maxSLAPage)
	start := min((page-1)*perPage, len(all))
	response.Paginated(w, all[start:min(start+perPage, len(all))], int64(len(all)), page, perPage)
}

// HandleSLATargets serves GET /api/availability/sla/targets: the targets as set, type
// defaults included, for the subject types the caller may read.
func (h *Handler) HandleSLATargets(w http.ResponseWriter, r *http.Request) {
	envID, types, ok := h.readableTypes(w, r)
	if !ok {
		return
	}
	all, err := h.svc.store.SLATargets(r.Context(), envID)
	if err != nil {
		h.logger.Error("availability: SLA targets read failed", "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityReadFailed, err)
		return
	}
	readable := map[string]bool{}
	for _, t := range types {
		readable[t] = true
	}
	out := []SLATarget{}
	for _, t := range all {
		if readable[t.SubjectType] {
			out = append(out, t)
		}
	}
	response.OK(w, out)
}

// targetSubject reads the subject a write names; no id means the default for its type.
func (h *Handler) targetSubject(w http.ResponseWriter, r *http.Request) (envID, subjType, subjID string, ok bool) {
	if envID, subjType, ok = h.scope(w, r); !ok {
		return "", "", "", false
	}
	subjID = strings.TrimSpace(r.URL.Query().Get("subject_id"))
	if len(subjID) > maxSubjectLen {
		response.BadRequestCode(w, r, ErrAvailabilitySubjectRequired)
		return "", "", "", false
	}
	return envID, subjType, subjID, true
}

// HandleSetSLATarget serves PUT /api/availability/sla/targets.
func (h *Handler) HandleSetSLATarget(w http.ResponseWriter, r *http.Request) {
	envID, subjType, subjID, ok := h.targetSubject(w, r)
	if !ok {
		return
	}
	var in SLATargetInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCode(w, r, ErrAvailabilityTarget)
		return
	}
	by := ""
	if u := auth.UserFromContext(r.Context()); u != nil {
		by = u.Username
	}
	if err := h.svc.SetSLATarget(r.Context(), envID, subjType, subjID, in, by); err != nil {
		if errors.Is(err, ErrTargetRange) || errors.Is(err, ErrTargetEmpty) {
			response.BadRequestCode(w, r, ErrAvailabilityTarget)
			return
		}
		h.logger.Error("availability: saving SLA target failed", "env", envID, "subject_type", subjType, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityTargetFailed, err)
		return
	}
	h.auditTarget(r, "availability.sla.set", subjType, subjID,
		fmt.Sprintf("env=%s uptime=%s availability=%s", envID, percentText(in.UptimeTarget), percentText(in.AvailabilityTarget)))
	response.OKMsg(w, r, MsgAvailabilityTargetSaved)
}

// HandleDeleteSLATarget serves DELETE /api/availability/sla/targets; the subject then follows its type's default.
func (h *Handler) HandleDeleteSLATarget(w http.ResponseWriter, r *http.Request) {
	envID, subjType, subjID, ok := h.targetSubject(w, r)
	if !ok {
		return
	}
	found, err := h.svc.store.DeleteSLATarget(r.Context(), envID, subjType, subjID)
	if err != nil {
		h.logger.Error("availability: removing SLA target failed", "env", envID, "subject_type", subjType, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityTargetFailed, err)
		return
	}
	if !found {
		response.NotFoundCode(w, r, ErrAvailabilityTargetMissing)
		return
	}
	h.auditTarget(r, "availability.sla.clear", subjType, subjID, "env="+envID)
	response.OKMsg(w, r, MsgAvailabilityTargetRemoved)
}

func (h *Handler) auditTarget(r *http.Request, action, subjType, subjID, details string) {
	if h.audit == nil {
		return
	}
	name := subjID
	if name == "" {
		name = "all " + subjType
	}
	h.audit.Log(r, audit.Entry{Action: action, EntityType: "sla_target", EntityID: subjType + "/" + subjID, EntityName: name, Details: details})
}

func percentText(p *float64) string {
	if p == nil {
		return "none"
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}
