// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	hostnamesc "github.com/therealmcsparrow/mcharbor/core/contracts/hostnames"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/pluginhostnames"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers GitOps routes on the protected router and returns the service,
// which main hands to AttachWriteback and AttachConfigBackup. A nil envs or stacks
// leaves previews or promotions unavailable; a nil coord polls on every node.
func Mount(app *router.AppDeps, coord coordc.Leader, envs envc.EphemeralProvisioner, stacks stacksc.OwnedDeployer) *Service {
	h := NewHandler(app)

	// Wired after construction rather than passed to NewService: the preview
	// path must honour environments.manage against a real principal, attribute a
	// teardown it performs on its own, and reach the environments service
	// without importing it.
	h.service.SetRBAC(app.RBACService)
	h.service.SetAudit(app.AuditLog)
	if app.RBACService != nil {
		h.service.SetStackPermission(func(ctx context.Context, userID, envID, stack string) (bool, error) {
			return app.RBACService.HasStackPermissionUnlessDenied(ctx, userID, envID, stack, rbac.PermStacksManage)
		})
	}
	h.service.SetEnvironmentResolver(func() (EnvironmentProvisioner, bool) {
		return envs, envs != nil
	})

	// A promotion deploys through the stacks module's owned-stack seam, fetched
	// into DATA_DIR and run on a background runner parented on the application
	// context, so shutdown cancels a deploy rather than orphaning it.
	h.service.SetStackResolver(func() (StackDeployer, bool) {
		return stacks, stacks != nil
	})
	if app.Config != nil {
		h.service.SetDataDir(app.Config.DataDir)
	}
	// A preview publishes its URL through whichever installed plugin declares a hostname
	// provider; the nil guard keeps an absent router from becoming a typed-nil interface.
	var pluginRoutes pluginhostnames.RouteServer
	if app.PluginRoutes != nil {
		pluginRoutes = app.PluginRoutes
	}
	h.service.SetHostnames(pluginhostnames.New(pluginRoutes, plugincaps.Default.HostnameProviders))
	h.service.SetBackgroundContext(app.ContextOrBackground())
	h.service.PurgeStaleCheckouts()

	// Launch the scheduler as a background process. In HA mode, the
	// coordinator elects one node to poll each tick.
	scheduler := NewScheduler(h.service, 60*time.Second)
	if coord != nil {
		scheduler = NewSchedulerWithCoordinator(h.service, 60*time.Second, coord, coord.NodeID())
	}
	// Demo mode never starts the poller: its pipelines point at forges that do
	// not exist, and its seeded previews must not be reaped under the viewer.
	if !coredemo.Active() {
		scheduler.Start()
	}
	h.service.SetScheduler(scheduler)

	// Protected routes — operators manage pipelines, approve promotions.
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/gitops", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/pipelines", h.HandleListPipelines)
			r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Post("/pipelines", h.HandleCreatePipeline, apispec.Request(CreatePipelineInput{}))
			r.Route("/pipelines/{id}", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/", h.HandleGetPipeline)
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Put("/", h.HandleUpdatePipeline, apispec.Request(UpdatePipelineInput{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsDelete)).Delete("/", h.HandleDeletePipeline)
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Post("/promote", h.HandlePromoteStage, apispec.Request(PromoteInput{}), apispec.Response(Promotion{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/promotions", h.HandleListPromotions, apispec.Paginated())
			})

			r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/approvals", h.HandleListApprovals, apispec.Response([]Approval{}), apispec.Query("status", ""))
			r.Route("/approvals/{id}", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsApprove)).Post("/approve", h.HandleApprove, apispec.Request(ApprovalInput{}), apispec.Response(Approval{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsApprove)).Post("/reject", h.HandleReject, apispec.Request(ApprovalInput{}), apispec.Response(Approval{}))
			})

			r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/hostname-providers", h.HandleListHostnameProviders, apispec.Response([]hostnamesc.Provider{}))
			r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/previews", h.HandleListPRPreviews, apispec.Query("pipelineId", ""))
			// Destroying a preview deletes an environment, so it is a delete
			// rather than a manage.
			r.With(rbac.RequirePermission(app.RBACService, PermGitopsDelete)).Delete("/previews/{id}", h.HandleDestroyPreview, apispec.Response(PRPreview{}))

			// Two-way GitOps: a stack's Git source and committing its saved edits
			// back. Writeback pushes to a shared repository, so it is a manage.
			r.Route("/stacks/{name}", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/source", h.HandleGetStackSource, apispec.Response(StackSource{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Put("/source", h.HandleSetStackSource, apispec.Request(StackSourceInput{}), apispec.Response(StackSource{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Delete("/source", h.HandleDeleteStackSource)
				// The vault secrets a deploy from the repository may reference. The handler adds
				// stacks.manage on the stack and secrets.use on each newly listed secret.
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Put("/allowed-secrets", h.HandleSetAllowedSecrets,
					apispec.Request(AllowedSecretsInput{}), apispec.Response(StackSource{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Post("/writeback", h.HandleStackWriteback, apispec.Request(WritebackInput{}), apispec.Response(WritebackResult{}))
				// Merging changes the shared remote, so it takes the approval key.
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsApprove)).Post("/pull-request/merge", h.HandleMergeStackPullRequest, apispec.Response(MergeResult{}))
			})

			// Stack configuration backup to Git. An unscoped plan covers every environment's stacks,
			// so it takes the backup and restore keys as global grants; a plan scoped to one
			// environment takes the same keys on that environment. The create handler checks the
			// plan's own scope because the gate here only sees ?env=.
			r.Route("/stack-backups", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermBackupsView)).Get("/", h.HandleListBackupPlans, apispec.Scoped(), apispec.Response([]BackupPlan{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermBackupsManage)).Post("/", h.HandleCreateBackupPlan, apispec.Scoped(), apispec.Request(BackupPlanInput{}), apispec.Response(BackupPlan{}))
				r.Route("/{planId}", func(r *apispec.Router) {
					r.Use(rbac.PinEnvToResource(h.planEnvironment))
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermBackupsManage)).Put("/", h.HandleUpdateBackupPlan, apispec.Request(BackupPlanInput{}), apispec.Response(BackupPlan{}))
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermBackupsDelete)).Delete("/", h.HandleDeleteBackupPlan)
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermBackupsManage)).Post("/run", h.HandleRunBackupPlan, apispec.Response(BackupRun{}))
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermBackupsView)).Get("/runs", h.HandleListBackupRuns, apispec.Response([]BackupRun{}))
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermRestoreView)).Get("/commits", h.HandleListBackupCommits, apispec.Response([]BackupCommit{}))
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermRestoreView)).Post("/restore/plan", h.HandleBackupRestorePlan, apispec.Request(BackupRestorePlanInput{}), apispec.Response(BackupRestorePreview{}))
					r.With(rbac.RequirePermission(app.RBACService, rbac.PermRestoreRun)).Post("/restore/apply", h.HandleBackupRestoreApply, apispec.Request(BackupRestoreInput{}))
				})
			})

			// The webhook secret is what authenticates every inbound delivery, so
			// reading whether one exists is a view and minting one is a manage.
			r.Route("/repos/{repoId}/webhook-secret", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/", h.HandleWebhookSecretStatus, apispec.Response(WebhookSecretStatus{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Post("/", h.HandleGenerateWebhookSecret, apispec.Response(WebhookSecretGenerated{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGitopsManage)).Delete("/", h.HandleClearWebhookSecret)
			})
			// What the push webhook received and did, newest first.
			r.With(rbac.RequirePermission(app.RBACService, PermGitopsView)).Get("/repos/{repoId}/push-deliveries", h.HandleListPushDeliveries, apispec.Response([]PushDelivery{}))
		})
	})

	// Public webhook route is mounted under a different prefix to avoid the chi
	// "Mount on existing path" panic. It carries no session because a forge
	// cannot present one.
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Route("/webhooks/gitops", func(r *apispec.Router) {
			r.Post("/pr", h.HandlePullRequestWebhook,
				apispec.Exempt("inbound webhook: authenticated by an HMAC-SHA256 over the raw request body, verified against the named repository's stored webhook secret before the payload is decoded or acted on; a repository with no secret is refused"),
				apispec.Query("repo", "The McHarbor repository id the delivery belongs to; required unless the body carries repoId."),
				apispec.Request(PullRequestInput{}))
			r.With(middleware.RateLimit(30, app.ClientKey)).Post("/push", h.HandlePushWebhook,
				apispec.Exempt("inbound webhook: authenticated by the forge's HMAC-SHA256 over the raw body (GitHub, Gitea) or secret token (GitLab), verified against the named repository's stored webhook secret before the payload is decoded; replays are refused by delivery id, the route is rate-limited and each accepted delivery is audited as gitops.push_received"),
				apispec.Query("repo", "The McHarbor repository id the push belongs to."),
				apispec.Response(PushOutcome{}))
		})
	})
	return h.service
}
