// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount builds the service over the vault, registry and post-build adapters
// main.go passes in, starts its scheduler and registers the routes. A nil coord
// lets every node run scheduled builds, the single-node behaviour.
func Mount(app *router.AppDeps, secretsResolver SecretResolver, registries RegistryCredentials, post PostBuild, coord coordc.Leader) *Service {
	dataDir := ""
	if app.Config != nil {
		dataDir = app.Config.DataDir
	}
	svc := NewService(NewStore(app.DB), app.DockerPool, app.Encryption, secretsResolver, registries, dataDir, app.Logger)
	svc.registryUse = registryUseFor(app.RBACService, svc.store)
	if app.AuditLog != nil {
		svc.audit = app.AuditLog
	}
	if coord != nil {
		svc.leader = func(ctx context.Context) bool { return coord.LeaderOf(ctx, leaderName) }
	}
	// Wired before Start: a scheduled build must never read a half-set adapter.
	svc.usePostBuild(post)
	// A context staged on this node is served to the node an agent reached instead, over the
	// signed node link; a nil link leaves every transfer local, the single-node behaviour.
	if app.NodeLink != nil {
		svc.useCluster(app.NodeLink.NodeID(), app.NodeLink)
	}
	svc.Start(app.ContextOrBackground())
	h := NewHandler(app, svc)
	rb := app.RBACService

	definitionEnv := func(r *http.Request) (string, bool, error) {
		return svc.store.DefinitionEnvironment(r.Context(), chi.URLParam(r, "id"))
	}
	runEnv := func(r *http.Request) (string, bool, error) {
		return svc.store.RunEnvironment(r.Context(), chi.URLParam(r, "runId"))
	}

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/builds", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(rb, PermBuildsView)).Get("/", h.HandleList, apispec.Response([]Definition{}))
			r.With(rbac.RequirePermission(rb, PermBuildsManage)).Post("/", h.HandleCreate, apispec.Request(DefinitionInput{}), apispec.Response(Definition{}))
			r.With(rbac.RequirePermission(rb, PermBuildsView)).Get("/builders", h.HandleListBuilders, apispec.Response([]Builder{}))
			r.Route("/builders/{envId}", func(r *apispec.Router) {
				r.Use(rbac.PinEnvToPath("envId"))
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Put("/", h.HandleFlagBuilder, apispec.Response(Builder{}))
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Delete("/", h.HandleUnflagBuilder)
				// Pruning destroys cache an operator cannot get back without rebuilding.
				r.With(rbac.RequirePermission(rb, PermBuildsDelete)).Post("/prune-cache", h.HandlePruneCache,
					apispec.Query("all", "true also removes cache still referenced by an image"), apispec.Response(CachePruneResult{}))
			})
			r.Route("/runs/{runId}", func(r *apispec.Router) {
				r.Use(rbac.PinEnvToResource(runEnv))
				r.With(rbac.RequirePermission(rb, PermBuildsView)).Get("/", h.HandleGetRun, apispec.Response(Run{}))
				r.With(rbac.RequirePermission(rb, PermBuildsView)).Get("/log", h.HandleRunLog,
					apispec.Query("offset", "Byte offset already read; only the text after it is returned"), apispec.Response(RunLog{}))
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Post("/cancel", h.HandleCancel, apispec.Response(Run{}))
			})
			r.Group(func(r *apispec.Router) {
				r.Use(rbac.PinEnvToResource(definitionEnv))
				r.With(rbac.RequirePermission(rb, PermBuildsView)).Get("/{id}", h.HandleGet, apispec.Response(Definition{}))
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Put("/{id}", h.HandleUpdate, apispec.Request(DefinitionInput{}), apispec.Response(Definition{}))
				r.With(rbac.RequirePermission(rb, PermBuildsDelete)).Delete("/{id}", h.HandleDelete, apispec.Response(Definition{}))
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Post("/{id}/run", h.HandleRun, apispec.Response(RunStarted{}))
				r.With(rbac.RequirePermission(rb, PermBuildsView)).Get("/{id}/runs", h.HandleRuns, apispec.Paginated())
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Post("/{id}/webhook-secret", h.HandleGenerateWebhookSecret, apispec.Response(WebhookSecret{}))
				r.With(rbac.RequirePermission(rb, PermBuildsManage)).Delete("/{id}/webhook-secret", h.HandleClearWebhookSecret, apispec.Response(Definition{}))
			})
		})
	})

	// A forge cannot present a session, so the push endpoint is public and
	// authenticated by the definition's own webhook secret instead.
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Route("/webhooks/builds", func(r *apispec.Router) {
			r.Post("/{id}", h.HandleWebhook,
				apispec.Exempt("inbound webhook: authenticated by an HMAC-SHA256 over the raw request body (GitHub, Gitea) or the secret token (GitLab), compared in constant time against the build definition's own encrypted webhook secret before the payload is read; a definition with no secret refuses every delivery"),
				apispec.Response(WebhookAccepted{}))
		})
		// An agent fetches a multi-platform build's context here with no session.
		r.Get("/builds/internal/agent-context/{transferId}", h.HandleAgentContext, apispec.Binary(),
			apispec.Exempt("agent transfer: a one-shot bearer token minted per run is the credential"))
	})
	return svc
}
