// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/agentrpc"
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	availabilityc "github.com/therealmcsparrow/mcharbor/core/contracts/availability"
	mfac "github.com/therealmcsparrow/mcharbor/core/contracts/mfa"
	pluginsc "github.com/therealmcsparrow/mcharbor/core/contracts/plugins"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/pluginhooks"
	"github.com/therealmcsparrow/mcharbor/core/pluginruntime"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
	aiproviders "github.com/therealmcsparrow/mcharbor/modules/ai_providers"
	modAppstore "github.com/therealmcsparrow/mcharbor/modules/appstore"
	pluginspkg "github.com/therealmcsparrow/mcharbor/modules/appstore/plugins"
	modAuth "github.com/therealmcsparrow/mcharbor/modules/auth"
	"github.com/therealmcsparrow/mcharbor/modules/backup_log"
	"github.com/therealmcsparrow/mcharbor/modules/catalogs"
	"github.com/therealmcsparrow/mcharbor/modules/cluster"
	"github.com/therealmcsparrow/mcharbor/modules/communications"
	"github.com/therealmcsparrow/mcharbor/modules/container_backups/snapshotdrivers"
	"github.com/therealmcsparrow/mcharbor/modules/dataroot"
	"github.com/therealmcsparrow/mcharbor/modules/environments"
	"github.com/therealmcsparrow/mcharbor/modules/identity"
	"github.com/therealmcsparrow/mcharbor/modules/incidents"
	"github.com/therealmcsparrow/mcharbor/modules/lifecycle"
	"github.com/therealmcsparrow/mcharbor/modules/reconciler"
	"github.com/therealmcsparrow/mcharbor/modules/registry"
	storagelocations "github.com/therealmcsparrow/mcharbor/modules/storage_locations"
)

// pluginRescanner is the slice of the plugin runtime a rescan needs; the runtime itself
// is held as the contract type on AppDeps.
type pluginRescanner interface {
	Rescan(ctx context.Context) error
}

// rescanPlugins re-populates the runtime's adapter, menu, widget and route registries
// without a restart; with no runtime there is nothing to rescan.
func (p *platform) rescanPlugins() error {
	rt, ok := p.app.PluginAdapters.(pluginRescanner)
	if !ok || rt == nil {
		return nil
	}
	return rt.Rescan(context.Background())
}

// init registers the plugin host: the plugin store, the package store a cluster shares,
// the repair of installed plugins and the runtime boot. Every module that reads the
// loaded runtime requires the key it provides, so the resolver mounts them after it.
func init() {
	module.Register(module.New("wiring.plugin_host", func(r module.Registrar) error {
		module.Require(r, platformKey)
		module.Require(r, catalogs.ServiceKey)
		module.Require(r, mfac.Key)
		module.Require(r, mfac.EnrollmentKey)
		// Optional, so the data-root module mounts first and its replayer hears every plugin load.
		module.Optional(r, dataroot.ReplayerKey)
		// Optional, so a directory or plugin-minted sign-in reaches the sign-in history and its notices.
		module.Optional(r, signin.Key)
		module.Optional(r, usernotice.Key)
		// Optional, so plugins reach the availability recorder when that module is loaded.
		module.Optional(r, availabilityc.RecorderKey)
		module.Provide(r, modAppstore.PluginStoreKey)
		module.Provide(r, pluginsc.Key)
		var (
			p    *platform
			sync func(context.Context)
			stop context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			p = module.Need(s, platformKey, &err)
			catalogSvc := module.Need(s, catalogs.ServiceKey, &err)
			verifier := module.Need(s, mfac.Key, &err)
			enrollment := module.Need(s, mfac.EnrollmentKey, &err)
			if err != nil {
				return err
			}
			var listeners []pluginruntime.PluginListener
			if replayer, ok := module.Lookup(s, dataroot.ReplayerKey); ok && replayer != nil {
				listeners = append(listeners, replayer)
			}
			sync, err = p.bootPlugins(s, catalogSvc, verifier, enrollment, listeners) //nolint:contextcheck // a store change rescans under the runtime's own context, long after boot
			return err
		})
		r.OnStart(func(boot context.Context) error {
			if sync == nil {
				return nil
			}
			var ctx context.Context
			ctx, stop = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: ends when OnStop cancels ctx.
			go func() {
				t := time.NewTicker(time.Minute)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						sync(ctx)
					}
				}
			}()
			return nil
		})
		r.OnStop(func(context.Context) error {
			stop()
			return nil
		})
		return nil
	}))
}

// bootPlugins builds the plugin store and boots the runtime. It returns the periodic
// package sync when this node shares packages with others, nil when it keeps them local.
func (p *platform) bootPlugins(s *module.Scope, catalogSvc *catalogs.Service, verifier mfac.Verifier, enrollment mfac.EnrollmentPolicy, listeners []pluginruntime.PluginListener) (func(context.Context), error) {
	cfg, logger, database, app := p.cfg, p.logger, p.database, p.app
	signIns, _ := module.Lookup(s, signin.Key)
	notices, _ := module.Lookup(s, usernotice.Key)
	// Plugin store (/api/appstore/plugins/*): reads settings_catalogs for the plugin kind
	// via the resolver, surfaces dev /mnt/plugins when configured. The installer
	// re-projects plugin-declared catalog sources after every install and uninstall, so
	// the category a plugin brings appears and disappears with it.
	pluginStoreHandler := pluginspkg.NewStoreHandler(database, pluginspkg.NewCatalogResolver(database), app.Encryption, logger, cfg.DataDir,
		catalogSvc.SeedPluginCatalogs, catalogSvc.PurgeKinds, pluginspkg.WithAuditOptions(audit.WithNodeID(cfg.NodeID)),
		// The installer re-projects the runtime's loaded view, and a change (install, uninstall,
		// enable, disable) drops cached permission sets and rescans before the response.
		pluginspkg.WithRuntimeLoaded(pluginspkg.PluginLoadedView(func() any { return app.PluginAdapters })),
		pluginspkg.WithOnChange(func(slug string) {
			p.rbacSvc.InvalidateCache("")
			if err := p.rescanPlugins(); err != nil {
				logger.Error("plugin runtime: rescan after change failed", "slug", slug, "error", err.Error())
			}
		}))
	if err := module.Set(s, modAppstore.PluginStoreKey, pluginStoreHandler); err != nil {
		return nil, err
	}
	// Where installed plugin packages live for the other nodes: the shared database, a
	// shared mount, or a storage location. Local keeps them in this node's DATA_DIR only,
	// which a standby cannot load from.
	pluginStoreSetting, err := pluginspkg.ParseStoreSetting(os.Getenv("MCHARBOR_PLUGIN_STORE"))
	if err != nil {
		logger.Error("invalid MCHARBOR_PLUGIN_STORE", "error", err)
		return nil, errBoot
	}
	startupReport := cluster.BuildStartupReport(context.Background(), database, cluster.StartupInputs{
		NodeID: p.coord.NodeID(), Driver: p.driverName, DataDir: cfg.DataDir, KeyFromEnv: cfg.EncryptionKey != "",
		TLSEnabled: cfg.TLSEnabled, TLSForceHTTPS: cfg.TLSForceHTTPS, PluginStore: pluginStoreSetting.Kind,
		// Refused is no longer a property of the mode value — active/active resolves
		// to itself — but of this node's gates, so it is read from readiness.
		HAMode:        p.haController.Mode(),
		HAModeRefused: p.haController.Mode() == cluster.ModeActiveActive && !p.clusterSvc.Readiness(context.Background(), cluster.TargetActiveActive).Ready,
	})
	startupReport.Log(logger)
	p.clusterSvc.SetStartupReport(startupReport)
	var packageInstaller *pluginspkg.DefaultInstaller
	if di, ok := pluginStoreHandler.Installer().(*pluginspkg.DefaultInstaller); ok {
		packageInstaller = di
		switch pluginStoreSetting.Kind {
		case pluginspkg.StoreDatabase:
			di.WithPackageStore(pluginspkg.NewDatabaseStore(database))
		case pluginspkg.StoreSharedFS:
			di.WithPackageStore(pluginspkg.NewSharedFSStore(pluginStoreSetting.Path))
		case pluginspkg.StoreObject:
			di.WithPackageStore(pluginspkg.NewObjectStore(storagelocations.NewObjectOperator(database, app.Encryption,
				func() any { return app.PluginAdapters }), pluginStoreSetting.Location))
		}
	}
	syncPackages := func(ctx context.Context) bool {
		if packageInstaller == nil || packageInstaller.PackageStore() == nil {
			return false
		}
		res, err := packageInstaller.Sync(ctx)
		if err != nil {
			logger.Error("plugins: package sync failed", "error", err)
			return false
		}
		for ref, why := range res.Failed {
			logger.Error("plugins: stored package refused", "plugin", ref, "error", why)
		}
		if len(res.Missing) > 0 {
			logger.Warn("plugins: installed but not in the package store", "plugins", res.Missing, "store", pluginStoreSetting.Kind)
		}
		if len(res.Placed) > 0 {
			logger.Info("plugins: placed from the package store", "plugins", res.Placed)
		}
		return len(res.Placed) > 0
	}
	syncPackages(context.Background())

	// Repair before the runtime dlopens anything: a core upgrade invalidates the ABI of
	// every installed .so, and the catalog is now the only place a matching build exists.
	// Demo mode shares the plugin files on disk with the real install, so it never
	// repairs them: a reinstall would change the real instance too.
	if !coredemo.Active() {
		pluginStoreHandler.Reconcile(context.Background(), logger)
	}
	// Synchronous, before router.New, so the very first /plugins/loader/* request sees
	// populated registries. A panic in one plugin's dlopen is caught per plugin in
	// core/pluginruntime; bootPluginRuntime's own recover is the safety net.
	var availability availabilityc.PluginRecorder
	if rec, ok := module.Lookup(s, availabilityc.RecorderKey); ok {
		availability = rec
	}
	bootPluginRuntime(app, database, p.dockerPool, p.enc, p.auditLog, p.rbacSvc, p.authSvc, verifier, enrollment, logger, cfg.DataDir, p.workflowBridge, p.agentBridge, p.bus, listeners, signIns, notices, availability)
	if rt, ok := app.PluginAdapters.(*pluginruntime.Runtime); ok && !coredemo.Active() {
		results := make(map[string]string)
		for slug, l := range rt.Loaded() {
			results[slug] = l.Err
		}
		pluginStoreHandler.SettleRepairState(context.Background(), results, logger)
	}
	rescanAfterSync := func(ctx context.Context) {
		if !syncPackages(ctx) {
			return
		}
		if rt, ok := app.PluginAdapters.(pluginRescanner); ok && rt != nil {
			if err := rt.Rescan(ctx); err != nil {
				logger.Error("plugin runtime: rescan after package sync failed", "error", err)
			}
		}
	}
	// Object storage is served by a storage plugin, so its packages can only be
	// fetched once the runtime has loaded that plugin.
	rescanAfterSync(context.Background())
	p.haController.SetOnPromote(rescanAfterSync)
	if err := module.Set(s, pluginsc.Key, app.PluginAdapters); err != nil {
		return nil, err
	}
	if pluginStoreSetting.Kind != pluginspkg.StoreLocal && !coredemo.Active() {
		return rescanAfterSync, nil
	}
	return nil, nil
}

// pluginRouterDeps adapts *router.AppDeps to pluginruntime.RouterDeps.
// *router.AppDeps has Mount{Protected,Auth,Public}Routes (the
// register helpers); pluginruntime.RouterDeps wants the same shape
// plus a string-typed HasPermission. AppDeps does NOT expose rbacSvc
// so we close over the local rbacSvc var instead of dereferencing
// app.RBACService. The rbac.Permission cast bridges the typed
// signature on the host side with the string signature the loader
// uses for plugin-contributed routes.
type pluginRouterDeps struct {
	app  *router.AppDeps
	rbac *rbac.Service
}

// The three Mount* methods keep their chi.Router signature deliberately:
// pluginruntime.RouterDeps is part of the contract every built plugin is
// compiled against, and widening it to the recording router would invalidate
// each installed .so. Plugin routes reach the API spec through the plugin route
// registry, which already knows their declared permissions, so unwrapping to
// the bare chi router here costs the spec nothing.

func (d *pluginRouterDeps) MountProtectedRoutes(fn func(chi.Router)) {
	d.app.RegisterProtectedRoutes(func(rt *apispec.Router) { fn(rt.Mux()) })
}

func (d *pluginRouterDeps) MountAuthRoutes(fn func(chi.Router)) {
	d.app.RegisterAuthRoutes(func(rt *apispec.Router) { fn(rt.Mux()) })
}

func (d *pluginRouterDeps) MountPublicRoutes(fn func(chi.Router)) {
	d.app.RegisterPublicRoutes(func(rt *apispec.Router) { fn(rt.Mux()) })
}

// HasPermission is the SDK-facing check used by plugin-internal code. It
// has no request context, so it sees the owner's set; plugin routes are
// fenced by the API key through HasPermissionInContext instead.
func (d *pluginRouterDeps) HasPermission(userID, envID, perm string) (bool, error) {
	return d.rbac.HasPermissionUnlessDenied(context.Background(), userID, envID, rbac.Permission(perm))
}

// HasPermissionInContext is HasPermission with the request context; a per-user deny
// override refuses here too, so PluginPermissionMiddleware and the plugin handles that
// ask it (registry, secrets) honour a deny.
func (d *pluginRouterDeps) HasPermissionInContext(ctx context.Context, userID, envID, perm string) (bool, error) {
	return d.rbac.HasPermissionUnlessDenied(ctx, userID, envID, rbac.Permission(perm))
}

// DecidePluginRoute gates a plugin route like a host route: a policy bound to the
// plugin's resource type decides when one matches, otherwise the role check stands.
func (d *pluginRouterDeps) DecidePluginRoute(r *http.Request, userID, envID, perm, pattern string) (bool, error) {
	return router.RBACPluginDecider{RBAC: d.rbac}.DecidePluginRoute(r, userID, envID, perm, pattern)
}

// SetPluginRoutes hands the plugin's routes to the live routing table.
//
// Unlike the Mount*Routes methods above, this one works after
// router.New has built the tree — which is the whole point: an App
// Store install, enable, update or uninstall happens while the server
// is running, and every one of them has to change what /api serves.
func (d *pluginRouterDeps) SetPluginRoutes(origin string, routes []pluginruntime.Route) {
	out := make([]router.PluginRoute, len(routes))
	for i, rt := range routes {
		out[i] = router.PluginRoute{Method: rt.Method, Pattern: rt.Pattern, AuthClass: rt.AuthClass, Permission: rt.Permission, Handler: rt.Handler}
	}
	d.app.PluginRoutes.Set(origin, out)
}

// PluginPermissionMiddleware is the router's plugin-route gate over these deps, which
// decide ABAC policies through DecidePluginRoute.
func (d *pluginRouterDeps) PluginPermissionMiddleware(perm, pattern string) func(http.Handler) http.Handler {
	return router.PluginPermissionMiddlewareFor(d, perm, pattern)
}

// dockerPoolAdapter wraps *docker.ClientPool so its
// (*docker.Client, error) Get return type matches
// pluginruntime.DockerPoolSource's (any, error) shape. IsAgentEnv
// already matches — only Get needs the type-relaxation adapter.
type dockerPoolAdapter struct {
	pool *docker.ClientPool
}

func (a *dockerPoolAdapter) Get(envID string) (any, error) {
	return a.pool.Get(envID)
}

func (a *dockerPoolAdapter) IsAgentEnv(envID string) bool {
	return a.pool.IsAgentEnv(envID)
}

// bootPluginRuntime constructs and invokes pluginruntime.Boot, then
// stores the resulting *Runtime on app.PluginAdapters so the loader
// endpoint surface can serve populated adapter / menu / widget / route
// / node maps. The DB tracker is a freshly-constructed *plugins.Service
// (the pluginstore handler has its own copy — they only share writes
// against the same DB tables).
//
// bootPluginRuntime is intentionally a function and not inlined so
// the panic recover + PlatformError handling can be unit-tested in
// isolation later. It is safe to call on any platform: non-Linux
// hosts log at info level and return without populating the runtime
// (the loader endpoints then return empty maps, same as the previous
// behavior).
func bootPluginRuntime(
	app *router.AppDeps,
	database *sql.DB,
	dockerPool *docker.ClientPool,
	enc *encryption.Service,
	auditLog *audit.Logger,
	rbacSvc *rbac.Service,
	authSvc *auth.Service,
	mfaVerifier mfac.Verifier,
	mfaEnrollment mfac.EnrollmentPolicy,
	logger *slog.Logger,
	dataDir string,
	workflowBridge pluginruntime.WorkflowTriggerSource,
	agentBridge *agentrpc.Bridge,
	bus *hooks.Bus,
	listeners []pluginruntime.PluginListener,
	signIns signin.Recorder,
	notices usernotice.Notifier,
	availability availabilityc.PluginRecorder,
) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("plugin runtime boot panicked", "panic", r)
		}
	}()

	tracker := pluginspkg.NewContributorAdapter(pluginspkg.NewService(database, nil, dataDir))
	provisioner := identity.NewHostProvisioner(database, enc, authSvc)

	rt, err := pluginruntime.Boot(
		context.Background(),
		dataDir,
		&pluginRouterDeps{app: app, rbac: rbacSvc},
		pluginruntime.HostServices{
			DB:         database,
			Encryption: enc,
			Logger:     logger,
			AuditLog:   auditLog,
			DockerPool: &dockerPoolAdapter{pool: dockerPool},
			// The Logging timeline. Without this a plugin's own objects —
			// virtual machines, storage pools — could only be audited, and the
			// page that answers "what happened to this guest" never saw them.
			Lifecycle: lifecycle.NewHostBridge(database),
			// The availability spans a plugin reports for the subject type it declares,
			// reached through a second interface on its Lifecycle handle.
			Availability: availability,
			// The Backups page's log. A backup provider writes here rather
			// than keeping its own table, so the feed stays one query with
			// one pagination.
			BackupLog: backup_log.NewService(database),
			// What an environment is called, for the plugins that name things
			// after it. They cannot read the environments table themselves.
			Environments: environments.NewPluginBridge(database),
			// Snapshot plugins wrap CLI tools that live on the machine
			// holding the data, which is the agent's host, not this
			// process. The bridge carries their calls across.
			SnapshotRPC: snapshotdrivers.NewRPCHandle(dockerPool),
			// The compute plugins drive QEMU and libcontainer on the agent's
			// host. They cannot do it in this process: a `docker compose up -d`
			// would kill every running VM, and taps created here would sit
			// behind Docker's NAT rather than on the LAN.
			AgentRPC: agentBridge,
			// The host bus events a plugin lists under hook-subscriber, delivered
			// to it as JSON on its own bounded worker.
			Hooks: pluginhooks.NewHub(bus, logger),
			// The vault a plugin reads secrets from on a user's behalf; the
			// view checks that user's secrets.view, which the vault does not.
			Secrets:    coresecrets.NewService(database, enc, rbacSvc.DenyAware()),
			Registries: registry.NewPluginSource(registry.NewService(database, enc), auditLog),
			Identity:   provisioner,
			// A directory sign-in the LDAP plugin checks itself still gets the
			// password login's lockout, MFA, enrolment gate and session.
			ExternalLogin: modAuth.NewExternalLoginWithNotices(app, mfaVerifier, mfaEnrollment, provisioner, notices),
			Sessions:      identity.NewHostSessionIssuerWithRecorder(authSvc, signIns),
			AI:            aiproviders.NewHostBridge(app),
			// Delivery bridges. Both read app.PluginAdapters lazily at
			// call time rather than capturing it here: the runtime is
			// the thing being booted, so it is still nil at this point.
			Storage: storagelocations.NewHostBridge(app, storagelocations.NewService(database, enc)),
			Comms:   communications.NewHostBridge(app),
			// The enabled catalog sources, so a plugin that ships its own
			// category — addon-compute's guest images — reads the rows an
			// operator manages in Settings instead of a registry of its own.
			Catalogs: pluginspkg.NewCatalogHandle(database),
			// Late-bound: the trigger service does not exist yet.
			Workflows: workflowBridge,
			// The incident engine and the reconciler keep their own plugin
			// registries; the runtime tells them what loads and unloads.
			// Extra listeners come from modules that opted in through a key, after the built-in two.
			Listeners: append([]pluginruntime.PluginListener{incidents.PluginSources{}, reconciler.PluginKindSources{}}, listeners...),
		},
		tracker,
	)
	if err != nil {
		platformErr, ok := errors.AsType[*pluginruntime.PlatformError](err)
		if ok {
			logger.Info("plugin runtime disabled on this platform", "reason", platformErr.Reason)
			return
		}
		logger.Error("plugin runtime boot failed", "error", err)
		return
	}

	app.PluginAdapters = rt
	telemetry.RegisterPlugins(rt.LoadCounts)

	// Re-project now that Boot has re-read every manifest. SeedDefaults ran
	// before the runtime existed, so without this a plugin whose manifest
	// changed its catalog URL in place — an in-tree plugin rebuilt into the
	// image — would publish the previous boot's URL for one more run.
	if err := catalogs.NewService(database).SeedPluginCatalogs(app.ContextOrBackground()); err != nil {
		logger.Error("publishing plugin catalogs failed", "error", err)
	}

	logger.Info("plugin runtime ready", "data_dir", dataDir)
}
