// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/updatechannel"
)

// Policy represents an auto-update policy.
type Policy struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ContainerMatch string `json:"containerMatch"` // glob or regex pattern for container names
	ImageMatch     string `json:"imageMatch"`     // glob or regex pattern for image names
	Schedule       string `json:"schedule"`       // cron expression
	Strategy       string `json:"strategy"`       // latest, semver, digest
	AutoRestart    bool   `json:"autoRestart"`
	Enabled        bool   `json:"enabled"`
	LastRunAt      string `json:"lastRunAt"`
	LastRunStatus  string `json:"lastRunStatus"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	// MinImageAgeHours holds back a new image until McHarbor has known it this long.
	MinImageAgeHours int `json:"minImageAgeHours"`
	// ScanGate refuses an image whose scan adds vulnerabilities at that level.
	ScanGate string `json:"scanGate"`
	// RollbackOnUnhealthy restores the old container when the new one fails its health wait.
	RollbackOnUnhealthy bool `json:"rollbackOnUnhealthy"`
	// HealthTimeoutSeconds is how long the new container has to become healthy.
	HealthTimeoutSeconds int `json:"healthTimeoutSeconds"`
	// SettleSeconds is how long a container without a healthcheck must stay running.
	SettleSeconds int `json:"settleSeconds"`
}

// gates is the policy's safety settings as the runner reads them.
func (p Policy) gates() PolicyGates {
	return PolicyGates{
		MinImageAgeHours: p.MinImageAgeHours, ScanGate: p.ScanGate, RollbackOnUnhealthy: p.RollbackOnUnhealthy,
		HealthTimeoutSeconds: p.HealthTimeoutSeconds, SettleSeconds: p.SettleSeconds,
	}
}

// UpdateHistory represents a single update execution record.
type UpdateHistory struct {
	ID         string `json:"id"`
	PolicyID   string `json:"policyId"`
	Container  string `json:"container"`
	OldImage   string `json:"oldImage"`
	NewImage   string `json:"newImage"`
	Status     string `json:"status"` // success, failure, skipped, rolled_back
	Message    string `json:"message"`
	ExecutedAt string `json:"executedAt"`
	// Detail is the runner's structured record; nil on rows written before it.
	Detail *HistoryDetail `json:"detail,omitempty"`
}

// CreatePolicyInput is the request body for creating a policy.
type CreatePolicyInput struct {
	Name             string `json:"name"`
	ContainerMatch   string `json:"containerMatch"`
	ImageMatch       string `json:"imageMatch"`
	Schedule         string `json:"schedule"`
	Strategy         string `json:"strategy"`
	AutoRestart      bool   `json:"autoRestart"`
	MinImageAgeHours int    `json:"minImageAgeHours"`
	ScanGate         string `json:"scanGate"`
	// RollbackOnUnhealthy defaults to true when left out; the two waits default when 0.
	RollbackOnUnhealthy  *bool `json:"rollbackOnUnhealthy,omitempty"`
	HealthTimeoutSeconds int   `json:"healthTimeoutSeconds,omitempty"`
	SettleSeconds        int   `json:"settleSeconds,omitempty"`
}

// UpdatePolicyInput is the request body for updating a policy.
type UpdatePolicyInput struct {
	Name                 *string `json:"name"`
	ContainerMatch       *string `json:"containerMatch"`
	ImageMatch           *string `json:"imageMatch"`
	Schedule             *string `json:"schedule"`
	Strategy             *string `json:"strategy"`
	AutoRestart          *bool   `json:"autoRestart"`
	Enabled              *bool   `json:"enabled"`
	MinImageAgeHours     *int    `json:"minImageAgeHours"`
	ScanGate             *string `json:"scanGate"`
	RollbackOnUnhealthy  *bool   `json:"rollbackOnUnhealthy"`
	HealthTimeoutSeconds *int    `json:"healthTimeoutSeconds"`
	SettleSeconds        *int    `json:"settleSeconds"`
}

// Handler holds dependencies for update HTTP handlers.
type Handler struct {
	app        *router.AppDeps
	service    *Service
	selfUpdate *SelfUpdateChecker
	runner     *ContainerRunner
	webhooks   *WebhookService
}

// NewHandler creates a new updates handler.
func NewHandler(app *router.AppDeps) *Handler {
	svc := NewService(app.DB)
	return &Handler{app: app, service: svc, selfUpdate: nil, webhooks: NewWebhookService(app.DB, app.Encryption)}
}

// SetSelfUpdateChecker injects the background self-update
// checker. Called from Mount() so the AppDeps wiring is complete
// before the checker is built.
func (h *Handler) SetSelfUpdateChecker(c *SelfUpdateChecker) {
	h.selfUpdate = c
}

// HandleList returns a paginated list of update policies.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	page, perPage := response.ParsePagination(r)

	items, total, err := h.service.List(r.Context(), page, perPage)
	if err != nil {
		h.app.Logger.Error("updates: list error", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}

	response.Paginated(w, items, total, page, perPage)
}

// HandleCreate creates a new update policy.
func (h *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var input CreatePolicyInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}

	if input.Name == "" {
		response.BadRequestCode(w, r, ErrUpdateNameRequired)
		return
	}
	if code, ok := validatePolicyFields(policyFields{
		schedule: &input.Schedule, strategy: &input.Strategy, minAge: &input.MinImageAgeHours, scanGate: &input.ScanGate,
		healthTimeout: &input.HealthTimeoutSeconds, settle: &input.SettleSeconds,
	}); !ok {
		response.BadRequestCode(w, r, code)
		return
	}

	policy, err := h.service.Create(r.Context(), input)
	if code, ok := gateErrorCode(err); ok {
		response.BadRequestCode(w, r, code)
		return
	}
	if err != nil {
		h.app.Logger.Error("updates: create error", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateCreateFailed, err)
		return
	}

	response.Created(w, policy)
}

// HandleGet returns a single update policy.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	policy, err := h.service.ByID(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("updates: get error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	if policy == nil {
		response.NotFoundCode(w, r, ErrUpdateNotFound)
		return
	}

	response.OK(w, policy)
}

// HandleUpdate updates an existing policy.
func (h *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var input UpdatePolicyInput
	if err := response.DecodeBody(r, &input); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if code, ok := validatePolicyFields(policyFields{
		schedule: input.Schedule, strategy: input.Strategy, minAge: input.MinImageAgeHours, scanGate: input.ScanGate,
		healthTimeout: input.HealthTimeoutSeconds, settle: input.SettleSeconds,
	}); !ok {
		response.BadRequestCode(w, r, code)
		return
	}

	policy, err := h.service.Update(r.Context(), id, input)
	if code, ok := gateErrorCode(err); ok {
		response.BadRequestCode(w, r, code)
		return
	}
	if err != nil {
		h.app.Logger.Error("updates: update error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrUpdateCreateFailed, err)
		return
	}
	if policy == nil {
		response.NotFoundCode(w, r, ErrUpdateNotFound)
		return
	}

	response.OK(w, policy)
}

// HandleDelete removes an update policy.
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	deleted, err := h.service.Delete(r.Context(), id)
	if err != nil {
		h.app.Logger.Error("updates: delete error", "error", err, "id", id)
		response.InternalErrorCause(w, r, ErrUpdateRemoveFailed, err)
		return
	}
	if !deleted {
		response.NotFoundCode(w, r, ErrUpdateNotFound)
		return
	}

	response.NoContent(w)
}

// githubRelease is a subset of the GitHub release API response.
type githubRelease struct {
	TagName     string        `json:"tag_name"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Body        string        `json:"body"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

// VersionCheck is the response for the check-update endpoint.
type VersionCheck struct {
	CurrentVersion  string `json:"currentVersion"`
	CurrentBuild    string `json:"currentBuild,omitempty"`
	LatestVersion   string `json:"latestVersion"`
	LatestBuild     string `json:"latestBuild,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	// LatestIsPrerelease labels the offered release as a prerelease.
	LatestIsPrerelease bool   `json:"latestIsPrerelease,omitempty"`
	ReleaseURL         string `json:"releaseUrl,omitempty"`
	PublishedAt        string `json:"publishedAt,omitempty"`
	ReleaseNotes       string `json:"releaseNotes,omitempty"`
}

// HandleCheckUpdate checks GitHub for a newer McHarbor release.
func (h *Handler) HandleCheckUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	st, err := h.selfUpdate.fetchRelease(ctx)
	if err != nil {
		h.app.Logger.Warn("updates: release check failed", "error", err)
		response.ErrCode(w, r, http.StatusBadGateway, i18n.ErrUpdateCheckFailed)
		return
	}
	response.OK(w, VersionCheck{
		CurrentVersion:     st.CurrentVersion,
		CurrentBuild:       st.CurrentBuild,
		LatestVersion:      st.LatestVersion,
		LatestBuild:        st.LatestBuild,
		UpdateAvailable:    st.UpdateAvailable,
		LatestIsPrerelease: st.LatestIsPrerelease,
		ReleaseURL:         st.ReleaseURL,
		PublishedAt:        st.PublishedAt,
		ReleaseNotes:       st.ReleaseNotes,
	})
}

// HandleState returns the cached self-update check result. The
// periodic checker writes to the settings table; this endpoint
// just reads it back so the frontend can poll for a new release
// without hammering the GitHub API.
func (h *Handler) HandleState(w http.ResponseWriter, r *http.Request) {
	settings, err := h.selfUpdate.Settings(r.Context())
	if err != nil {
		h.app.Logger.Error("self-update: load settings for state", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	state := h.selfUpdate.State()
	if state.LatestVersion == "" {
		// Force a one-shot check so the first poll returns something
		// actionable rather than a perpetual "checking..." spinner.
		if settings.Enabled {
			if s, err := h.selfUpdate.CheckNow(r.Context()); err == nil {
				state = s
			}
		}
	}
	state.IntervalHours = settings.IntervalHours
	state = h.hideDisallowed(r.Context(), state)
	response.OK(w, state)
}

// hideDisallowed drops a cached prerelease offer the McHarbor switch no longer
// allows. The cache is filtered when a check writes it, so a switch turned off
// afterwards would otherwise keep offering the prerelease until the next check.
func (h *Handler) hideDisallowed(ctx context.Context, state SelfUpdateState) SelfUpdateState {
	channels, err := updatechannel.Load(ctx, h.app.DB)
	if err != nil {
		h.app.Logger.Warn("self-update: reading update channels for the state", "error", err)
		channels = updatechannel.Settings{}
	}
	if channels.Allows(updatechannel.PathMcHarbor, state.LatestVersion) {
		return state
	}
	state.LatestVersion, state.LatestBuild = "", ""
	state.UpdateAvailable, state.LatestIsPrerelease = false, false
	state.ReleaseURL, state.PublishedAt, state.ReleaseNotes = "", "", ""
	return state
}

// HandleGetSettings returns the operator-facing self-update config.
func (h *Handler) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.selfUpdate.Settings(r.Context())
	if err != nil {
		h.app.Logger.Error("self-update: load settings", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	response.OK(w, settings)
}

// HandleSaveSettings persists the operator-facing self-update
// configuration. A zero `intervalHours` resets to the default
// (24h); values are clamped to the [1, 168] hour range.
func (h *Handler) HandleSaveSettings(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	var in SelfUpdateSettings
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	// The route is gated by updates.manage; enabling an automatic
	// install (restarts McHarbor) or agent updates (restarts agents)
	// additionally needs the permission the manual action requires.
	current, err := h.selfUpdate.Settings(r.Context())
	if err != nil {
		h.app.Logger.Error("self-update: load settings before save", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	if in.AutoInstall && !current.AutoInstall && !h.userHasGlobal(r, user.ID, rbac.PermSystemManage) {
		response.ForbiddenCode(w, r, i18n.ErrForbidden)
		return
	}
	if in.AutoUpdateAgents && !current.AutoUpdateAgents && !h.userHasGlobal(r, user.ID, rbac.PermEnvironmentsManage) {
		response.ForbiddenCode(w, r, i18n.ErrForbidden)
		return
	}
	if !ValidSchedule(in) {
		response.BadRequestCodeWithData(w, r, i18n.ErrInvalidBody, map[string]string{"reason": "bad_cron"})
		return
	}
	saved, err := h.selfUpdate.SaveSettings(r.Context(), in)
	if err != nil {
		h.app.Logger.Error("self-update: save settings", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	// Restart the ticker so the new interval takes effect
	// immediately rather than at the next scheduled tick.
	if in.Enabled {
		// The app's lifetime, not the request's: the loop must outlive this call.
		h.selfUpdate.Restart(h.app.ContextOrBackground()) //nolint:contextcheck // the loop must live as long as the app, so it cannot inherit the request context
	}
	response.OK(w, saved)
}

// userHasGlobal reports whether the user holds perm at global scope.
// The synthetic "system" user (AUTH_DISABLE) always passes, matching
// rbac.RequireGlobalPermission.
func (h *Handler) userHasGlobal(r *http.Request, userID string, perm rbac.Permission) bool {
	if userID == "system" {
		return true
	}
	if h.app.RBACService == nil {
		return false
	}
	ok, err := h.app.RBACService.HasPermissionUnlessDenied(r.Context(), userID, "", perm)
	if err != nil {
		h.app.Logger.Error("self-update: permission check failed", "permission", string(perm), "error", err)
		return false
	}
	return ok
}

// HandleAgentInventory serves GET /updates/agents.
//
// Read-only: the table behind the update buttons, so an operator can see what
// is connected, what it is running and what would be touched before touching
// anything.
func (h *Handler) HandleAgentInventory(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	if h.selfUpdate == nil || h.selfUpdate.agentUpdate == nil {
		response.InternalErrorCode(w, r, ErrAgentUpdateFailed)
		return
	}

	rows, target, err := h.selfUpdate.agentUpdate.Inventory(r.Context(), h.app.DB)
	if err != nil {
		h.app.Logger.Error("self-update: agent inventory", "error", err)
		response.InternalErrorCause(w, r, ErrAgentUpdateFailed, err)
		return
	}

	settings, err := h.selfUpdate.Settings(r.Context())
	if err != nil {
		h.app.Logger.Error("self-update: settings for agent inventory", "error", err)
		response.InternalErrorCause(w, r, ErrAgentUpdateFailed, err)
		return
	}

	_, updating := h.selfUpdate.agentUpdate.RunStates()
	_, targetBuild := h.selfUpdate.agentUpdate.GlobalTarget(r.Context())
	response.OK(w, map[string]any{
		"agents":         rows,
		"targetVersion":  target,
		"targetBuild":    targetBuild,
		"updating":       updating,
		"excludedEnvIds": settings.AgentExcludedEnvIDs,
	})
}

// UpdateAgentsRequest optionally limits an agent update sweep to these
// environments; empty means every updatable agent not excluded in settings.
type UpdateAgentsRequest struct {
	EnvIDs []string `json:"envIds"`
}

// HandleUpdateAgents runs one agent update sweep now: every connected
// agent older than the target version is told to replace itself. The
// sweep bypasses the periodic retry backoff because the operator asked.
func (h *Handler) HandleUpdateAgents(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrAuthRequired)
		return
	}
	if h.selfUpdate == nil || h.selfUpdate.agentUpdate == nil {
		response.InternalErrorCode(w, r, ErrAgentUpdateFailed)
		return
	}
	settings, err := h.selfUpdate.Settings(r.Context())
	if err != nil {
		h.app.Logger.Error("self-update: load settings before agent sweep", "error", err)
		response.InternalErrorCause(w, r, ErrAgentUpdateFailed, err)
		return
	}
	// An optional selection. Rather than a second code path, the chosen agents
	// are expressed as an exclusion of everything else, so one sweep implementation
	// serves both buttons and the configured exclusions still apply.
	var body UpdateAgentsRequest
	if err := response.DecodeBody(r, &body); err != nil {
		h.app.Logger.Debug("self-update: agent sweep without a usable selection body", "error", err)
	}

	excluded := settings.AgentExcludedEnvIDs
	if len(body.EnvIDs) > 0 {
		chosen := make(map[string]bool, len(body.EnvIDs))
		for _, id := range body.EnvIDs {
			chosen[strings.TrimSpace(id)] = true
		}
		if rows, _, err := h.selfUpdate.agentUpdate.Inventory(r.Context(), h.app.DB); err == nil {
			for _, row := range rows {
				if !chosen[row.EnvID] {
					excluded = append(excluded, row.EnvID)
				}
			}
		}
	}

	// Started rather than awaited. Each agent's acknowledgement can take
	// minutes, and holding the response open for all of them is what made the
	// table one spinner with nothing to say. Per-agent state is published as
	// the sweep moves, and the table polls the inventory for it.
	target := h.selfUpdate.agentUpdate.TargetVersion(r.Context())
	queued := h.selfUpdate.agentUpdate.StartUpdate(r.Context(), true, excluded)

	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "agents_update",
		EntityType: "agent",
		EntityID:   target,
		EntityName: "mcharbor-agent",
		Details: fmt.Sprintf("Agent update sweep started by %s: %d agent(s) queued for %s",
			user.Username, queued, target),
	})

	response.OK(w, struct {
		Message string `json:"message"`
		Code    string `json:"code"`
		Queued  int    `json:"queued"`
		Target  string `json:"targetVersion"`
	}{
		Message: i18n.T(i18n.FromContext(r.Context()), MsgAgentUpdateTriggered),
		Code:    string(MsgAgentUpdateTriggered),
		Queued:  queued,
		Target:  target,
	})
}

// DismissRequest names the release version the operator no longer wants to be told about.
type DismissRequest struct {
	Version string `json:"version"`
}

// HandleDismiss records that the operator has seen the current
// latest version so the in-app banner stops highlighting it.
func (h *Handler) HandleDismiss(w http.ResponseWriter, r *http.Request) {
	var req DismissRequest
	if err := response.DecodeBody(r, &req); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := h.selfUpdate.Dismiss(r.Context(), req.Version); err != nil {
		h.app.Logger.Error("self-update: dismiss", "error", err)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}
	response.OK(w, map[string]any{"ok": true})
}

// HandleHistory returns update execution history for a policy.
func (h *Handler) HandleHistory(w http.ResponseWriter, r *http.Request) {
	policyID := chi.URLParam(r, "id")
	page, perPage := response.ParsePagination(r)

	items, total, err := h.service.History(r.Context(), policyID, page, perPage)
	if err != nil {
		h.app.Logger.Error("updates: history list error", "error", err, "policyId", policyID)
		response.InternalErrorCause(w, r, ErrUpdateListFailed, err)
		return
	}

	response.Paginated(w, items, total, page, perPage)
}

// policyEnvironment is the rbac.PinEnvToResource resolver for /updates/{id}.
func (h *Handler) policyEnvironment(r *http.Request) (string, bool, error) {
	envID, found, err := h.service.PolicyEnvironment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.app.Logger.Error("updates: resolving the policy", "error", err)
	}
	return envID, found, err
}

// policyFields are the fields a create or update may carry; a nil pointer is a
// field the request left alone.
type policyFields struct {
	schedule, strategy    *string
	minAge                *int
	scanGate              *string
	healthTimeout, settle *int
}

// validatePolicyFields checks each field on its own; settle against the timeout is
// judged once both are known, by normalizeGates in the service.
func validatePolicyFields(f policyFields) (i18n.MsgCode, bool) {
	if f.schedule != nil && !validCron(*f.schedule) {
		return ErrUpdateInvalidSchedule, false
	}
	if f.strategy != nil && !validStrategy(*f.strategy) {
		return ErrUpdateStrategyUnsupported, false
	}
	if f.minAge != nil && (*f.minAge < 0 || *f.minAge > MaxImageAgeHours) {
		return ErrUpdateInvalidImageAge, false
	}
	if f.scanGate != nil {
		if _, err := normalizeGates(PolicyGates{ScanGate: *f.scanGate}); err != nil {
			return ErrUpdateInvalidScanGate, false
		}
	}
	if f.healthTimeout != nil && *f.healthTimeout != 0 &&
		(*f.healthTimeout < MinHealthTimeoutSeconds || *f.healthTimeout > MaxHealthTimeoutSeconds) {
		return ErrUpdateInvalidHealthTimeout, false
	}
	if f.settle != nil && (*f.settle < 0 || *f.settle > MaxSettleSeconds) {
		return ErrUpdateInvalidSettle, false
	}
	return "", true
}

// gateErrorCode maps a gate validation failure from the service to its code.
func gateErrorCode(err error) (i18n.MsgCode, bool) {
	switch {
	case errors.Is(err, ErrInvalidHealthTimeout):
		return ErrUpdateInvalidHealthTimeout, true
	case errors.Is(err, ErrInvalidSettle):
		return ErrUpdateInvalidSettle, true
	case errors.Is(err, ErrInvalidScanGate):
		return ErrUpdateInvalidScanGate, true
	case errors.Is(err, ErrInvalidImageAge):
		return ErrUpdateInvalidImageAge, true
	}
	return "", false
}
