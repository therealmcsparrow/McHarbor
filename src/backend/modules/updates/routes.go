// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/nativeupdate"
	"github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/core/updatechannel"
	"github.com/therealmcsparrow/mcharbor/modules/agentreleases"
)

// Mount registers auto-update policy module routes; bins is the agent module's
// served-binary lookup, wired by main. A nil coord makes this node run every
// scheduled check. main passes the returned handler to AttachContainerRunner.
func Mount(app *router.AppDeps, bins AgentBinaries, coord coordc.Leader) *Handler {
	h := NewHandler(app)
	dispatcher := notify.NewDispatcher(app.DB, app.Encryption, coresecrets.NewChannelLinkResolver(app.DB, app.Encryption))
	checker := NewSelfUpdateChecker(app.DB, dispatcher, app.Logger)
	if coord != nil {
		checker = NewSelfUpdateCheckerWithCoordinator(app.DB, dispatcher, app.Logger, coord, coord.NodeID())
	}
	if err := checker.Load(app.ContextOrBackground()); err != nil {
		app.Logger.Warn("self-update: load cached state failed", "error", err)
	}
	// Automatic install reuses the manual self-update path; automatic
	// agent updates talk to the live agent pool.
	imageForVersion = coredocker.ImageForVersion
	if app.Config != nil && nativeupdate.IsNativeKind(app.Config.InstallKind) {
		// A native install has no image; it installs the release's package for its kind instead.
		native := nativeupdate.New(app.Config.InstallKind, app.Config.DataDir, app.Logger)
		checker.SetApplier(nativeApplier(native), nil)
	} else {
		checker.SetApplier(func(ctx context.Context, targetImage string) error {
			_, err := coredocker.ApplyLocalSelfUpdate(ctx, targetImage)
			return err
		}, coredocker.CurrentMcHarborImage)
	}
	releases := agentreleases.Shared(app)
	releasesHandler := agentreleases.NewHandler(app, releases)
	agentUpdater := NewAgentUpdater(app.AgentPool, app.Logger, releases, bins)
	if link := app.NodeLink; link != nil && link.Owners() != nil {
		agentUpdater.ShareAttempts(app.DB, link.NodeID())
		agentUpdater.SetRemoteAgents(func(ctx context.Context) []string {
			return remoteAgentEnvIDs(ctx, link.Owners(), app.Logger)
		})
	}
	checker.SetAgentUpdater(agentUpdater)
	checker.SetBusyChecker(DBBusyChecker(app.DB))
	h.SetSelfUpdateChecker(checker)
	if settings, err := checker.Settings(app.ContextOrBackground()); err == nil && settings.Enabled {
		checker.Start(app.ContextOrBackground())
	}
	if releases != nil {
		releases.RunScheduler(app.ContextOrBackground(), releaseNotifier(dispatcher, app), releaseLeader(coord))
	}

	// A registry cannot present a session, so deliveries are public and
	// authenticated by the webhook's own secret instead.
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Route("/webhooks/updates", func(r *apispec.Router) {
			r.Post("/{id}", h.HandleWebhookDelivery,
				apispec.Exempt("inbound webhook: authenticated by an HMAC-SHA256 over the raw request body (GitHub, generic), the secret in the Authorization header (Harbor) or the secret token in the query (Docker Hub), compared in constant time against the webhook's own encrypted secret before the payload is read; a replayed delivery is refused for 24 hours and a delivery whose own timestamp is older than 12 hours is refused outright"),
				apispec.Response(WebhookAccepted{}))
		})
	})

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/updates", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/", h.HandleList, apispec.Paginated())
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/", h.HandleCreate, apispec.Request(CreatePolicyInput{}), apispec.Response(Policy{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/check", h.HandleCheckUpdate)
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/state", h.HandleState)
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/settings", h.HandleGetSettings)
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/settings", h.HandleSaveSettings, apispec.Request(SelfUpdateSettings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/channels", h.HandleGetChannels, apispec.Response(updatechannel.Settings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/channels", h.HandlePutChannels, apispec.Request(updatechannel.Patch{}), apispec.Response(updatechannel.Settings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/dismiss", h.HandleDismiss, apispec.Request(DismissRequest{}))
			// The container update runner's master switch; off until an operator turns it on.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/runner", h.HandleGetRunner, apispec.Response(RunnerSettings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/runner", h.HandlePutRunner, apispec.Request(RunnerSettings{}), apispec.Response(RunnerSettings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermEnvironmentsView)).Get("/agents", h.HandleAgentInventory)
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermEnvironmentsManage)).Post("/agents/update", h.HandleUpdateAgents, apispec.Request(UpdateAgentsRequest{}))
			mountAgentReturnRoutes(r, app.RBACService, h)
			// Registry webhooks: a secret is created, rotated and removed here; deliveries arrive on the public route below.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/webhooks", h.HandleListWebhooks, apispec.Response([]Webhook{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/webhooks", h.HandleCreateWebhook, apispec.Request(CreateWebhookInput{}), apispec.Response(WebhookSecret{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/webhooks/{webhookId}/scope", h.HandleSetWebhookScope, apispec.Request(WebhookScopeInput{}), apispec.Response(Webhook{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/webhooks/{webhookId}/rotate", h.HandleRotateWebhook, apispec.Response(WebhookSecret{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Delete("/webhooks/{webhookId}", h.HandleDeleteWebhook)
			// The agent release store. Reading is updates.view; pulling, deleting,
			// choosing the target and the schedule are updates.manage, like the
			// McHarbor self-update settings they mirror. Rolling a target out to
			// agents stays behind environments.manage on /agents/update above.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/agents/releases", releasesHandler.HandleList, apispec.Response(agentreleases.Overview{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/agents/releases/settings", releasesHandler.HandleGetSettings, apispec.Response(agentreleases.Settings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/agents/releases/settings", releasesHandler.HandleSaveSettings, apispec.Request(agentreleases.Settings{}), apispec.Response(agentreleases.Settings{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/agents/releases/check", releasesHandler.HandleCheck, apispec.Response(agentreleases.State{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/agents/releases/target", releasesHandler.HandleSetTarget, apispec.Request(agentreleases.SetTargetRequest{}), apispec.Response(agentreleases.ActionResponse{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/agents/releases/{version}/pull", releasesHandler.HandlePull, apispec.Query("build", "Pull this build (yyyyMMddHHmm) instead of the newest; an older build is pinned until another is pulled."), apispec.Response(agentreleases.ActionResponse{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Delete("/agents/releases/{version}", releasesHandler.HandleDelete, apispec.Query("build", "The stored build to delete; required once the version has more than one."), apispec.Response(agentreleases.ActionResponse{}))
			r.Group(func(r *apispec.Router) {
				r.Use(rbac.PinEnvToResource(h.policyEnvironment))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/{id}", h.HandleGet, apispec.Response(Policy{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Put("/{id}", h.HandleUpdate, apispec.Request(UpdatePolicyInput{}), apispec.Response(Policy{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Delete("/{id}", h.HandleDelete)
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesView)).Get("/{id}/history", h.HandleHistory, apispec.Paginated())
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/{id}/run", h.HandleRunNow, apispec.Response(RunStartResult{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermUpdatesManage)).Post("/{id}/history/{historyId}/apply", h.HandleApplyOverride, apispec.Response(UpdateHistory{}))
			})
		})
	})
	return h
}

// mountAgentReturnRoutes registers the agent return and pin routes under /agents.
// A prerelease agent returns to stable only for a caller holding both keys:
// /agents/update needs environments.manage today, and updates.manage alone would
// widen who can move an agent. Releasing the pin takes the same two keys.
func mountAgentReturnRoutes(r *apispec.Router, svc *rbac.Service, h *Handler) {
	r.Route("/agents/{envId}", func(r *apispec.Router) {
		r.Use(rbac.PinEnvToPath("envId"))
		r.With(rbac.RequirePermission(svc, rbac.PermUpdatesManage), rbac.RequirePermission(svc, rbac.PermEnvironmentsManage)).Post("/return", h.HandleAgentReturn)
		r.With(rbac.RequirePermission(svc, rbac.PermUpdatesManage), rbac.RequirePermission(svc, rbac.PermEnvironmentsManage)).Delete("/pin", h.HandleAgentPinRemove)
	})
}

// coordinatorLeader adapts the HA coordinator to the runner's leader check; nil
// when the instance runs without one, which makes every node the leader.
func coordinatorLeader(coord coordc.Leader) func(ctx context.Context) bool {
	if coord == nil {
		return nil
	}
	return func(ctx context.Context) bool { return coord.LeaderOf(ctx, leaderName) }
}

// AttachContainerRunner wires the container update runner into h, the handler
// Mount returned, once the modules it reaches are mounted, and starts its
// scheduler; main calls it after scans.
func AttachContainerRunner(app *router.AppDeps, h *Handler, coord coordc.Leader, targets UpdateTargets, scanner ImageScanner) *ContainerRunner {
	if h == nil {
		app.Logger.Warn("container updates: the updates module is not mounted; runner not started")
		return nil
	}
	var recorder auditRecorder
	if app.AuditLog != nil {
		recorder = app.AuditLog
	}
	if moved, err := migrateLegacyGates(app.ContextOrBackground(), app.DB); err != nil {
		app.Logger.Warn("container updates: moving gates out of settings failed", "error", err)
	} else if moved > 0 {
		app.Logger.Info("container updates: moved policy gates into their columns", "policies", moved)
	}
	runner := NewContainerRunner(app.DB, targets, scanner, recorder, app.Logger)
	runner.leader = coordinatorLeader(coord)
	h.runner = runner
	runner.trigger = NewEventTrigger(runner, app.ContextOrBackground)
	runner.Start(app.ContextOrBackground())
	return runner
}
