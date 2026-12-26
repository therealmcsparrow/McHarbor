// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxBuckets caps a timeline, so a strip never asks for more cells than it can draw.
const maxBuckets = 365

// maxSubjectsPage caps the subjects page; each row costs one span read.
const maxSubjectsPage = 100

// windows are the named windows a client may ask for instead of from/to.
var windows = map[string]time.Duration{
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
	"90d": 90 * 24 * time.Hour,
}

// errWindow is a window the handler refuses.
var errWindow = errors.New("availability: invalid window")

// PermissionChecker is the part of the RBAC service the handler needs to gate a plugin's
// subject type on the plugin's own key, beyond the route's availability.view.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error)
}

// Handler serves the availability API.
type Handler struct {
	svc    *Service
	caps   *plugincaps.Registry
	perms  PermissionChecker
	audit  *audit.Logger
	logger *slog.Logger
}

// NewHandler returns the handler over svc; caps is where plugin subject types are read.
func NewHandler(svc *Service, caps *plugincaps.Registry, perms PermissionChecker, auditLog *audit.Logger, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, caps: caps, perms: perms, audit: auditLog, logger: logger}
}

// subjectTypes returns the types the caller may read in envID: the host's own, and each
// loaded plugin's declared type whose read key the caller holds there.
func (h *Handler) subjectTypes(r *http.Request, envID string) ([]SubjectType, error) {
	out := []SubjectType{{Type: SubjectContainer, LabelKey: "subjectTypes.container"}, {Type: SubjectEnvironment, LabelKey: "subjectTypes.environment"}}
	if h.caps == nil {
		return out, nil
	}
	for _, c := range h.caps.AvailabilitySources() {
		if c.SubjectType == SubjectContainer || c.SubjectType == SubjectEnvironment {
			continue
		}
		ok, err := h.may(r, envID, c.Permission)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, SubjectType{Type: c.SubjectType, LabelKey: c.LabelKey, LabelNS: c.LabelNS, Plugin: c.Plugin})
		}
	}
	return out, nil
}

func (h *Handler) may(r *http.Request, envID, perm string) (bool, error) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		return false, nil
	}
	if user.ID == "system" {
		return true, nil
	}
	if h.perms == nil {
		return false, nil
	}
	return h.perms.HasPermission(r.Context(), user.ID, envID, rbac.Permission(perm))
}

// scope reads ?env= and ?subject_type= and checks the caller may read that type there.
// It writes the refusal itself and returns ok=false.
func (h *Handler) scope(w http.ResponseWriter, r *http.Request) (envID, subjType string, ok bool) {
	envID = response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrAvailabilityEnvRequired)
		return "", "", false
	}
	subjType = r.URL.Query().Get("subject_type")
	if subjType == SubjectContainer || subjType == SubjectEnvironment {
		return envID, subjType, true
	}
	if !subjectTypeRE.MatchString(subjType) || h.caps == nil {
		response.BadRequestCode(w, r, ErrAvailabilitySubjectType)
		return "", "", false
	}
	c, found := h.caps.AvailabilitySource(subjType)
	if !found {
		response.BadRequestCode(w, r, ErrAvailabilitySubjectType)
		return "", "", false
	}
	allowed, err := h.may(r, envID, c.Permission)
	if err != nil {
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return "", "", false
	}
	if !allowed {
		response.ForbiddenCode(w, r, i18n.ErrRBACPermissionDenied)
		return "", "", false
	}
	return envID, subjType, true
}

// parseWindow reads ?window= (24h, 7d, 30d, 90d) or ?from=&to= (RFC 3339), defaulting to
// the last fallback; the window ends no later than now and spans at most a year.
func parseWindow(r *http.Request, now time.Time, fallback time.Duration) (time.Time, time.Time, error) {
	q := r.URL.Query()
	if name := q.Get("window"); name != "" {
		d, ok := windows[name]
		if !ok {
			return time.Time{}, time.Time{}, errWindow
		}
		return now.Add(-d), now, nil
	}
	if q.Get("from") == "" && q.Get("to") == "" {
		return now.Add(-fallback), now, nil
	}
	to := now
	if raw := q.Get("to"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, errWindow
		}
		to = t
	}
	from, err := time.Parse(time.RFC3339, q.Get("from"))
	if err != nil || !from.Before(to) || to.Sub(from) > maxWindow {
		return time.Time{}, time.Time{}, errWindow
	}
	return from, to, nil
}

func (h *Handler) subject(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := strings.TrimSpace(r.URL.Query().Get("subject_id"))
	if id == "" || len(id) > maxSubjectLen {
		response.BadRequestCode(w, r, ErrAvailabilitySubjectRequired)
		return "", false
	}
	return id, true
}

// HandleUptime returns one subject's uptime over a window.
func (h *Handler) HandleUptime(w http.ResponseWriter, r *http.Request) {
	envID, subjType, ok := h.scope(w, r)
	if !ok {
		return
	}
	subjID, ok := h.subject(w, r)
	if !ok {
		return
	}
	from, to, err := parseWindow(r, h.svc.now(), 24*time.Hour)
	if err != nil {
		response.BadRequestCode(w, r, ErrAvailabilityWindow)
		return
	}
	u, err := h.svc.Uptime(r.Context(), envID, subjType, subjID, from, to)
	if err != nil {
		h.logger.Error("availability: uptime read failed", "env", envID, "subject_type", subjType, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityReadFailed, err)
		return
	}
	response.OK(w, u)
}

// HandleTimeline returns one subject's bucketed history over a window.
func (h *Handler) HandleTimeline(w http.ResponseWriter, r *http.Request) {
	envID, subjType, ok := h.scope(w, r)
	if !ok {
		return
	}
	subjID, ok := h.subject(w, r)
	if !ok {
		return
	}
	from, to, err := parseWindow(r, h.svc.now(), 30*24*time.Hour)
	if err != nil {
		response.BadRequestCode(w, r, ErrAvailabilityWindow)
		return
	}
	buckets := 90
	if raw := r.URL.Query().Get("buckets"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxBuckets {
			response.BadRequestCode(w, r, ErrAvailabilityWindow)
			return
		}
		buckets = n
	}
	tl, err := h.svc.Timeline(r.Context(), envID, subjType, subjID, from, to, buckets)
	if err != nil {
		h.logger.Error("availability: timeline read failed", "env", envID, "subject_type", subjType, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityReadFailed, err)
		return
	}
	response.OK(w, tl)
}

// HandleSubjects lists an environment's subjects with current status and 24 h, 7 d and
// 30 d availability. Without ?subject_type= it lists every type the caller may read.
func (h *Handler) HandleSubjects(w http.ResponseWriter, r *http.Request) {
	envID, types, ok := h.readableTypes(w, r)
	if !ok {
		return
	}
	page, perPage := response.ParsePagination(r)
	perPage = min(perPage, maxSubjectsPage)
	items, total, err := h.svc.Subjects(r.Context(), envID, types, page, perPage)
	if err != nil {
		h.logger.Error("availability: subjects read failed", "env", envID, "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilityReadFailed, err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}

// HandleSubjectTypes lists the subject types the caller may read in ?env=, with the label
// each one's owner declared.
func (h *Handler) HandleSubjectTypes(w http.ResponseWriter, r *http.Request) {
	envID := response.ParseEnvID(r)
	if envID == "" {
		response.BadRequestCode(w, r, ErrAvailabilityEnvRequired)
		return
	}
	types, err := h.subjectTypes(r, envID)
	if err != nil {
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return
	}
	response.OK(w, types)
}

// HandleGetSettings returns the retention setting.
func (h *Handler) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	response.OK(w, Settings{RetentionDays: ReadRetentionDays(r.Context(), h.svc.db)})
}

// HandleUpdateSettings stores the retention setting and audits the change.
func (h *Handler) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var in Settings
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCode(w, r, ErrAvailabilityRetention)
		return
	}
	before := ReadRetentionDays(r.Context(), h.svc.db)
	if err := WriteRetentionDays(r.Context(), h.svc.db, in.RetentionDays); err != nil {
		if errors.Is(err, ErrRetentionOutOfRange) {
			response.BadRequestCode(w, r, ErrAvailabilityRetention)
			return
		}
		h.logger.Error("availability: saving settings failed", "error", err)
		response.InternalErrorCause(w, r, ErrAvailabilitySettingsFailed, err)
		return
	}
	if h.audit != nil {
		h.audit.Log(r, audit.Entry{
			Action:      "availability.settings.update",
			EntityType:  "setting",
			EntityID:    RetentionKey,
			EntityName:  RetentionKey,
			Details:     fmt.Sprintf("retention_days=%d", in.RetentionDays),
			StateBefore: strconv.Itoa(before),
			StateAfter:  strconv.Itoa(in.RetentionDays),
		})
	}
	response.OKMsg(w, r, MsgAvailabilitySettingsSaved)
}

// readableTypes returns the one ?subject_type= asked for, or every type the caller may read
// in ?env=. It has written the refusal when ok is false.
func (h *Handler) readableTypes(w http.ResponseWriter, r *http.Request) (envID string, types []string, ok bool) {
	if r.URL.Query().Get("subject_type") != "" {
		env, subjType, ok := h.scope(w, r)
		return env, []string{subjType}, ok
	}
	if envID = response.ParseEnvID(r); envID == "" {
		response.BadRequestCode(w, r, ErrAvailabilityEnvRequired)
		return "", nil, false
	}
	allowed, err := h.subjectTypes(r, envID)
	if err != nil {
		response.InternalErrorCause(w, r, i18n.ErrInternalServer, err)
		return "", nil, false
	}
	for _, t := range allowed {
		types = append(types, t.Type)
	}
	return envID, types, true
}
