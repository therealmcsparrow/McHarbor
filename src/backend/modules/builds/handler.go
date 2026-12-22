// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// maxWebhookBody bounds an inbound delivery; a push payload is far smaller.
const maxWebhookBody = 1 << 20

// Handler serves the builds routes.
type Handler struct {
	app     *router.AppDeps
	service *Service
}

// NewHandler returns a Handler over service. narrow deps: the service is built
// in Mount with the vault and registry adapters main.go passes in.
func NewHandler(app *router.AppDeps, service *Service) *Handler {
	return &Handler{app: app, service: service}
}

func username(r *http.Request) string {
	if u := auth.UserFromContext(r.Context()); u != nil {
		return u.Username
	}
	return ""
}

func userID(r *http.Request) string {
	if u := auth.UserFromContext(r.Context()); u != nil {
		return u.ID
	}
	return ""
}

// writeErr maps a service error onto its status and code.
func (h *Handler) writeErr(w http.ResponseWriter, r *http.Request, op string, fallback i18n.MsgCode, err error) {
	if code, ok := codeFor(err); ok {
		response.BadRequestCause(w, r, code, err)
		return
	}
	var denied *secrets.ReferenceDeniedError
	if errors.As(err, &denied) {
		writeSecretRefDenied(w, r, denied)
		return
	}
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFoundCode(w, r, ErrBuildNotFound)
	case errors.Is(err, ErrNameTaken):
		response.ConflictCode(w, r, ErrBuildNameTaken)
	case errors.Is(err, ErrAlreadyRunning):
		response.ConflictCode(w, r, ErrBuildAlreadyRunning)
	case errors.Is(err, ErrRunNotActive):
		response.ConflictCode(w, r, ErrBuildRunNotActive)
	case errors.Is(err, ErrDemoMode):
		response.ConflictCode(w, r, ErrBuildDemoMode)
	default:
		h.app.Logger.Error("builds: "+op+" failed", "error", err)
		response.InternalErrorCause(w, r, fallback, err)
	}
}

// viewableOn answers, once per environment, whether the caller holds
// builds.view there; a list is filtered by it rather than by the route's ?env=.
func (h *Handler) viewableOn(r *http.Request) func(envID string) (bool, error) {
	seen := map[string]bool{}
	return func(envID string) (bool, error) {
		if ok, done := seen[envID]; done {
			return ok, nil
		}
		ok, err := h.app.RBACService.AllowedOn(r, envID, PermBuildsView)
		if err != nil {
			return false, err
		}
		seen[envID] = ok
		return ok, nil
	}
}

// gateSecretRefs refuses to save a definition that reads the vault unless the
// caller could reveal the builder environment's secrets themselves.
func (h *Handler) gateSecretRefs(w http.ResponseWriter, r *http.Request, in DefinitionInput) bool {
	if !referencesSecret(in) {
		return true
	}
	return h.app.RBACService.GateOn(w, r, in.BuilderEnvironmentID, rbac.PermSecretsReveal)
}

// HandleList returns the definitions on builders the caller may view.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.store.ListDefinitions(r.Context())
	if err != nil {
		h.writeErr(w, r, "listing definitions", ErrBuildListFailed, err)
		return
	}
	allowed := h.viewableOn(r)
	out := make([]Definition, 0, len(list))
	for _, d := range list {
		ok, err := allowed(d.BuilderEnvironmentID)
		if err != nil {
			h.writeErr(w, r, "checking builds.view", ErrBuildListFailed, err)
			return
		}
		if ok {
			out = append(out, d)
		}
	}
	response.OK(w, out)
}

// HandleGet returns one definition.
func (h *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	d, err := h.service.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeErr(w, r, "loading a definition", ErrBuildListFailed, err)
		return
	}
	response.OK(w, d)
}

// HandleCreate stores a definition. The body names the builder, so the caller
// must hold builds.manage there as well as on the request's own environment.
func (h *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var in DefinitionInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if !h.app.RBACService.GateOn(w, r, in.BuilderEnvironmentID, PermBuildsManage) || !h.gateSecretRefs(w, r, in) {
		return
	}
	ctx, links := secrets.CollectLinks(r.Context())
	d, err := h.service.Create(ctx, in, userID(r), username(r))
	if err != nil {
		h.writeErr(w, r, "creating a definition", ErrBuildSaveFailed, err)
		return
	}
	details := "image build from " + d.RepoURL + " to " + d.Repository
	if linked := links.String(); linked != "" {
		details += "; " + linked
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.create", Severity: "info", EntityType: "build_definition",
		EntityID: d.ID, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
		Details: details,
	})
	response.Created(w, d)
}

// HandleUpdate replaces a definition; moving it to another builder needs
// builds.manage on the new builder too.
func (h *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	var in DefinitionInput
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if !h.app.RBACService.GateOn(w, r, in.BuilderEnvironmentID, PermBuildsManage) || !h.gateSecretRefs(w, r, in) {
		return
	}
	ctx, links := secrets.CollectLinks(r.Context())
	d, err := h.service.Update(ctx, chi.URLParam(r, "id"), in)
	if err != nil {
		h.writeErr(w, r, "updating a definition", ErrBuildSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.update", Severity: "info", EntityType: "build_definition",
		EntityID: d.ID, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
		Details: links.String(),
	})
	response.OK(w, d)
}

// HandleDelete removes a definition with its whole history.
func (h *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	d, err := h.service.Delete(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeErr(w, r, "deleting a definition", ErrBuildDeleteFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.delete", Severity: "warning", EntityType: "build_definition",
		EntityID: d.ID, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
		Details: "build definition and its history deleted",
	})
	response.OK(w, d)
}

// HandleRun queues a manual run. The run outlives the request, so it is bound
// to the application context rather than to r.
func (h *Handler) HandleRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	run, err := h.service.Run(h.app.ContextOrBackground(), id, TriggerManual, username(r)) //nolint:contextcheck // the run outlives the request that started it
	if err != nil {
		h.writeErr(w, r, "starting a build", ErrBuildRunStartFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.run", Severity: "info", EntityType: "build_definition",
		EntityID: id, EntityName: run.DefinitionName, EnvironmentID: run.EnvironmentID, Details: "build run " + run.ID + " started",
	})
	response.Created(w, RunStarted{Run: *run})
}

// HandleRuns pages a definition's history.
func (h *Handler) HandleRuns(w http.ResponseWriter, r *http.Request) {
	page, perPage := response.ParsePagination(r)
	runs, total, err := h.service.store.ListRuns(r.Context(), chi.URLParam(r, "id"), page, perPage)
	if err != nil {
		h.writeErr(w, r, "listing runs", ErrBuildListFailed, err)
		return
	}
	response.Paginated(w, runs, total, page, perPage)
}

// HandleGetRun returns one run without its log.
func (h *Handler) HandleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.service.store.Run(r.Context(), chi.URLParam(r, "runId"))
	if errors.Is(err, ErrNotFound) {
		response.NotFoundCode(w, r, ErrBuildRunNotFound)
		return
	}
	if err != nil {
		h.writeErr(w, r, "loading a run", ErrBuildListFailed, err)
		return
	}
	response.OK(w, run)
}

// HandleRunLog returns a run's log from ?offset=, for a polling viewer.
func (h *Handler) HandleRunLog(w http.ResponseWriter, r *http.Request) {
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil {
		offset = 0
	}
	log, err := h.service.store.RunLog(r.Context(), chi.URLParam(r, "runId"), offset)
	if errors.Is(err, ErrNotFound) {
		response.NotFoundCode(w, r, ErrBuildRunNotFound)
		return
	}
	if err != nil {
		h.writeErr(w, r, "reading a run log", ErrBuildListFailed, err)
		return
	}
	response.NoStore(w)
	response.OK(w, log)
}

// HandleCancel stops an active run.
func (h *Handler) HandleCancel(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")
	err := h.service.Cancel(r.Context(), runID)
	if errors.Is(err, ErrNotFound) {
		response.NotFoundCode(w, r, ErrBuildRunNotFound)
		return
	}
	if err != nil {
		h.writeErr(w, r, "cancelling a run", ErrBuildCancelFailed, err)
		return
	}
	run, err := h.service.store.Run(r.Context(), runID)
	if err != nil {
		h.writeErr(w, r, "loading a run", ErrBuildCancelFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.cancel", Severity: "warning", EntityType: "build_run",
		EntityID: run.ID, EntityName: run.DefinitionName, EnvironmentID: run.EnvironmentID,
	})
	response.OK(w, run)
}

// HandleListBuilders returns the flagged builders the caller may view.
func (h *Handler) HandleListBuilders(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.store.ListBuilders(r.Context())
	if err != nil {
		h.writeErr(w, r, "listing builders", ErrBuildListFailed, err)
		return
	}
	allowed := h.viewableOn(r)
	out := make([]Builder, 0, len(list))
	for _, b := range list {
		ok, err := allowed(b.EnvironmentID)
		if err != nil {
			h.writeErr(w, r, "checking builds.view", ErrBuildListFailed, err)
			return
		}
		if ok {
			b.MultiPlatform = h.service.MultiPlatformStatus(r.Context(), b.EnvironmentID)
			out = append(out, b)
		}
	}
	response.OK(w, out)
}

// HandleFlagBuilder marks the path's environment as a builder. Nothing is ever
// flagged implicitly, the McHarbor host included.
func (h *Handler) HandleFlagBuilder(w http.ResponseWriter, r *http.Request) {
	envID := chi.URLParam(r, "envId")
	b, err := h.service.FlagBuilder(r.Context(), envID, username(r))
	if err != nil {
		h.writeErr(w, r, "flagging a builder", ErrBuildBuilderSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.builder.flag", Severity: "warning", EntityType: "environment",
		EntityID: envID, EnvironmentID: envID, Details: "environment may now run image builds",
	})
	response.OK(w, b)
}

// HandleUnflagBuilder removes the builder flag from the path's environment.
func (h *Handler) HandleUnflagBuilder(w http.ResponseWriter, r *http.Request) {
	envID := chi.URLParam(r, "envId")
	if err := h.service.store.UnflagBuilder(r.Context(), envID); err != nil {
		if errors.Is(err, ErrNotFound) {
			response.NotFoundCode(w, r, ErrBuildNotBuilder)
			return
		}
		h.writeErr(w, r, "unflagging a builder", ErrBuildBuilderSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.builder.unflag", Severity: "info", EntityType: "environment",
		EntityID: envID, EnvironmentID: envID, Details: "environment no longer runs image builds",
	})
	response.OK(w, map[string]string{"environmentId": envID})
}

// HandlePruneCache prunes a builder's build cache; ?all=true removes the
// cache still in use by an image as well.
func (h *Handler) HandlePruneCache(w http.ResponseWriter, r *http.Request) {
	envID := chi.URLParam(r, "envId")
	ok, err := h.service.store.IsBuilder(r.Context(), envID)
	if err != nil {
		h.writeErr(w, r, "checking a builder", ErrBuildCachePruneFailed, err)
		return
	}
	if !ok {
		response.BadRequestCode(w, r, ErrBuildNotBuilder)
		return
	}
	res, err := h.service.PruneCache(r.Context(), envID, r.URL.Query().Get("all") == "true")
	if err != nil {
		h.app.Logger.Error("builds: pruning build cache failed", "error", err, "env", envID)
		response.InternalErrorCause(w, r, ErrBuildCachePruneFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.cache.prune", Severity: "warning", EntityType: "environment",
		EntityID: envID, EnvironmentID: envID,
		Details: "build cache pruned: " + strconv.Itoa(res.CachesDeleted) + " entries, " + strconv.FormatUint(res.SpaceReclaimed, 10) + " bytes",
	})
	response.OK(w, res)
}

// HandleGenerateWebhookSecret mints a definition's webhook secret and returns
// it once; calling it again rotates it.
func (h *Handler) HandleGenerateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	d, err := h.service.Get(r.Context(), id)
	if err != nil {
		h.writeErr(w, r, "loading a definition", ErrBuildWebhookSecretFailed, err)
		return
	}
	secret, err := h.service.GenerateWebhookSecret(r.Context(), id)
	if err != nil {
		h.writeErr(w, r, "generating a webhook secret", ErrBuildWebhookSecretFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.webhook_secret.generated", Severity: "warning", EntityType: "build_definition",
		EntityID: id, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
		Details: "a new build webhook secret was generated; the previous one no longer verifies",
	})
	response.Created(w, WebhookSecret{DefinitionID: id, Secret: secret, Path: "/api/webhooks/builds/" + id})
}

// HandleClearWebhookSecret removes the secret, refusing every later delivery.
func (h *Handler) HandleClearWebhookSecret(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	d, err := h.service.Get(r.Context(), id)
	if err != nil {
		h.writeErr(w, r, "loading a definition", ErrBuildSaveFailed, err)
		return
	}
	if err := h.service.ClearWebhookSecret(r.Context(), id); err != nil {
		h.writeErr(w, r, "clearing a webhook secret", ErrBuildSaveFailed, err)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action: "build.webhook_secret.cleared", Severity: "info", EntityType: "build_definition",
		EntityID: id, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
	})
	response.OK(w, d)
}

// HandleWebhook is the public push endpoint. It verifies the signature before
// reading the payload, and answers every refusal with the same code.
func (h *Handler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil || len(body) > maxWebhookBody {
		response.BadRequestCode(w, r, ErrBuildWebhookRefused)
		return
	}
	d, err := h.service.VerifyWebhook(r.Context(), id, body, WebhookHeaders{
		HubSignature:   r.Header.Get("X-Hub-Signature-256"),
		GiteaSignature: r.Header.Get("X-Gitea-Signature"),
		GitLabToken:    r.Header.Get("X-Gitlab-Token"),
	})
	if unseal.Refuse(w, r, err) {
		return
	}
	if err != nil {
		if !errors.Is(err, ErrWebhookSignature) && !errors.Is(err, ErrNotFound) {
			h.app.Logger.Error("builds: verifying a webhook failed", "error", err, "definition", id)
		}
		response.UnauthorizedCode(w, r, ErrBuildWebhookRefused)
		return
	}
	if err := h.service.AcceptDelivery(r.Context(), d.ID, r.Header, body); err != nil {
		if errors.Is(err, ErrWebhookReplay) {
			response.ConflictCode(w, r, ErrBuildWebhookReplay)
			return
		}
		h.writeErr(w, r, "recording a webhook delivery", ErrBuildRunStartFailed, err)
		return
	}
	event := r.Header.Get("X-GitHub-Event") + r.Header.Get("X-Gitea-Event") + r.Header.Get("X-Gitlab-Event")
	if event == "ping" {
		response.OK(w, WebhookAccepted{Started: false, Reason: "ping"})
		return
	}
	if pushed := pushRef(body); !refMatches(pushed, d.Ref) {
		response.OK(w, WebhookAccepted{Started: false, Reason: "ref " + pushed + " is not " + d.Ref})
		return
	}
	pinned := *d
	pinned.pinSHA = pushSHA(body)
	run, err := h.service.startRun(h.app.ContextOrBackground(), &pinned, TriggerWebhook, "webhook") //nolint:contextcheck // the run outlives the delivery that started it
	if errors.Is(err, ErrAlreadyRunning) {
		response.OK(w, WebhookAccepted{Started: false, Reason: "already running"})
		return
	}
	if err != nil {
		h.writeErr(w, r, "starting a webhook build", ErrBuildRunStartFailed, err)
		return
	}
	h.service.recordSystem(r.Context(), "build.run", d.ID, d.Name, d.BuilderEnvironmentID, "webhook build "+run.ID+" started")
	response.OK(w, WebhookAccepted{Started: true, RunID: run.ID})
}
