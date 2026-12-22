// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/agentrpc"
	"github.com/therealmcsparrow/mcharbor/core/apppaths"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/backupcrypto"
	"github.com/therealmcsparrow/mcharbor/core/bootstrapfs"
	"github.com/therealmcsparrow/mcharbor/core/config"
	alertingc "github.com/therealmcsparrow/mcharbor/core/contracts/alerting"
	"github.com/therealmcsparrow/mcharbor/core/contracts/tlsreload"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/envredact"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/httpx"
	coreinstancebackup "github.com/therealmcsparrow/mcharbor/core/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/keymaterial"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
	"github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
	"github.com/therealmcsparrow/mcharbor/core/statshub"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
	appversion "github.com/therealmcsparrow/mcharbor/core/version"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
	"github.com/therealmcsparrow/mcharbor/modules/activity"
	modAgent "github.com/therealmcsparrow/mcharbor/modules/agent"
	"github.com/therealmcsparrow/mcharbor/modules/alerts"
	apikeys "github.com/therealmcsparrow/mcharbor/modules/api_keys"
	modAudit "github.com/therealmcsparrow/mcharbor/modules/audit"
	"github.com/therealmcsparrow/mcharbor/modules/autoheal"
	"github.com/therealmcsparrow/mcharbor/modules/cluster"
	containerbackups "github.com/therealmcsparrow/mcharbor/modules/container_backups"
	"github.com/therealmcsparrow/mcharbor/modules/containers"
	dockerinfo "github.com/therealmcsparrow/mcharbor/modules/docker_info"
	"github.com/therealmcsparrow/mcharbor/modules/encryptionkeys"
	"github.com/therealmcsparrow/mcharbor/modules/git"
	"github.com/therealmcsparrow/mcharbor/modules/metrics"
	"github.com/therealmcsparrow/mcharbor/modules/push"
	"github.com/therealmcsparrow/mcharbor/modules/reconciler"
	"github.com/therealmcsparrow/mcharbor/modules/settings"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
	"github.com/therealmcsparrow/mcharbor/modules/support"
	"github.com/therealmcsparrow/mcharbor/modules/system"
	"github.com/therealmcsparrow/mcharbor/modules/workflows"
)

// errBoot is a startup failure that was already logged; run exits 1 on it.
var errBoot = errors.New("startup failed")

// platform is every shared service the process builds before any module mounts: the
// storage, security, cluster and collector layer modules are handed through module keys.
// Its background workers are started by the modules that own them (addJob, module.RunJob);
// the few that must run before any module mounts start here and stop in reverse in close.
type platform struct {
	cfg          *config.Config
	dataDir      string
	secretPinned bool
	logger       *slog.Logger
	logRing      *support.LogRing
	bus          *hooks.Bus
	enc          *encryption.Service
	database     *sql.DB
	driverName   string
	coord        *coordinator.Coordinator
	backupCrypto *backupcrypto.Service
	agentPool    *agent.AgentPool
	nodeLink     *nodelink.Link
	dockerPool   *docker.ClientPool
	authSvc      *auth.Service
	auditLog     *audit.Logger
	rbacSvc      *rbac.Service
	app          *router.AppDeps
	// deployHub is the one DeployHub every stacks.Service of this process takes part in, so a
	// deploy through the module, a build, the App Store, the reconciler or a workflow node
	// fires the same events and hooks.
	deployHub *stacks.DeployHub

	statsHub           *statshub.Hub
	metricsCollector   *metrics.Collector
	alertsService      *alerts.Service
	incidentRoute      *alertingc.IncidentRoute
	auditLoggingSvc    *modAudit.LoggingService
	auditLogForwarder  *modAudit.LogForwarderWorker
	reconcileResponder *reconciler.Responder
	pushSvc            *push.Service
	clusterSvc         *cluster.Service
	clusterRegistry    *cluster.Registry
	haController       *cluster.HAController
	containerBackupSvc *containerbackups.Service

	// Built here rather than by a module because more than one module, or the server
	// itself, holds the same instance.
	agentBridge      *agentrpc.Bridge
	tlsHolder        *tlsreload.Holder
	restartSvc       *system.Service
	workflowBridge   *workflows.PluginWorkflowBridge
	selfRestart      atomic.Bool
	restartRequested chan struct{}
	// keyReloader is the encryption key ring this node booted; the encryptionkeys module drives it.
	keyReloader *encryptionkeys.Reloader
	// sealGate is this node's vault seal state; it boots the key ring after an unseal.
	sealGate *unseal.Controller

	closers []func()
	// jobs are the background workers built here and started by the module that owns
	// each, through module.RunJob, once every module has mounted.
	jobs []platformJob
}

// platformJob is one worker the platform builds and a module starts.
type platformJob struct {
	key *module.Key[module.Job]
	job module.Job
}

// addJob records a worker for the module that declared key to start and stop.
func (p *platform) addJob(key *module.Key[module.Job], job module.Job) {
	p.jobs = append(p.jobs, platformJob{key: key, job: job})
}

// noCtx adapts a worker whose Start and Stop take no context and return nothing.
func noCtx(start, stop func()) module.Job {
	return module.JobFuncs{
		StartFunc: func(context.Context) error { start(); return nil },
		StopFunc:  func(context.Context) error { stop(); return nil },
	}
}

// withCtx adapts a worker whose Start takes the context it runs under; it gets the boot
// context without its cancellation, as it got context.Background() before.
func withCtx(start func(context.Context), stop func()) module.Job {
	return module.JobFuncs{
		StartFunc: func(ctx context.Context) error { start(context.WithoutCancel(ctx)); return nil },
		StopFunc:  func(context.Context) error { stop(); return nil },
	}
}

// onClose registers fn to run at shutdown; close runs them last-registered first, the
// order main's defers ran in.
func (p *platform) onClose(fn func()) { p.closers = append(p.closers, fn) }

// close stops everything the platform started.
func (p *platform) close() {
	for i := len(p.closers) - 1; i >= 0; i-- {
		p.closers[i]()
	}
	p.closers = nil
}

// newPlatform prepares the data directory, finishes an interrupted restore, loads the
// configuration and builds the platform. On error the returned platform is still closed by
// the caller, so whatever started before the failure stops.
func newPlatform() (*platform, error) {
	p := &platform{restartRequested: make(chan struct{}, 1), deployHub: stacks.NewDeployHub()}
	if err := p.prepare(); err != nil {
		return p, err
	}
	for _, step := range []func() error{p.openDatabase, p.startCollectors, p.buildSecurity, p.buildCluster, p.startBackups} {
		if err := step(); err != nil {
			return p, err
		}
	}
	p.agentBridge = agentrpc.NewInstalled(p.dockerPool, p.logger)
	p.tlsHolder = tlsreload.NewHolder()
	p.restartSvc = system.NewService(p.dockerPool, p.logger)
	p.workflowBridge = workflows.NewPluginWorkflowBridge()
	return p, nil
}

// prepare runs everything before the logger exists, then builds the logger, tracing and
// the hook bus.
func (p *platform) prepare() error {
	p.dataDir = apppaths.DataDir()
	if err := bootstrapfs.EnsureDirs(p.dataDir); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to prepare data directory: %v\n", err)
		return errBoot
	}
	// Whether the operator pinned the secret, read before it is filled in from
	// the data directory: a restore must not replace what the environment re-applies.
	p.secretPinned = secretFromOperator()

	// A restore that was interrupted is finished or undone before anything
	// reads the key, the secret or the certificates it may have replaced.
	if msg, err := coreinstancebackup.Recover(p.dataDir, probeRestoreMarker); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to recover an interrupted instance restore: %v\n", err)
		return errBoot
	} else if msg != "" {
		fmt.Fprintf(os.Stderr, "Instance restore: %s\n", msg)
	}
	if !p.secretPinned {
		secret, err := bootstrapfs.EnsureSecret(p.dataDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to prepare session secret: %v\n", err)
			return errBoot
		}
		if err := os.Setenv("MCHARBOR_SECRET", secret); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to export session secret: %v\n", err)
			return errBoot
		}
	}

	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		return errBoot
	}
	if !p.secretPinned {
		adoptGeneratedSecret(cfg)
	}
	p.cfg = cfg
	// Demo mode is decided once, here, before anything opens a database or
	// starts a job that could reach real infrastructure.
	if _, err := coredemo.Load(cfg.DataDir); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read the demo marker: %v\n", err)
		return errBoot
	}

	logOpts := &slog.HandlerOptions{Level: cfg.LogSlogLevel()}
	var handler slog.Handler
	if cfg.LogJSON {
		handler = slog.NewJSONHandler(os.Stdout, logOpts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, logOpts)
	}
	// The support bundle reads recent server logs from this ring; stdout keeps no history.
	p.logRing = support.NewLogRing(500)
	handler = p.logRing.Handler(handler)
	// Every line names the node that wrote it; a cluster's logs are read side by side.
	cfg.NodeID = coordinator.ResolveNodeID(cfg.NodeID)
	p.logger = slog.New(handler.WithAttrs([]slog.Attr{slog.String("node_id", cfg.NodeID)}))

	tracesEndpoint := cfg.TracesEndpoint()
	if coredemo.Active() {
		tracesEndpoint = ""
	}
	shutdownTracing, err := telemetry.SetupTracing(context.Background(), tracesEndpoint)
	if err != nil {
		p.logger.Error("OpenTelemetry tracing not started", "error", err)
	} else if telemetry.TracingEnabled() {
		p.logger.Info("OpenTelemetry tracing enabled")
	}
	p.onClose(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTracing(ctx); err != nil {
			p.logger.Warn("OpenTelemetry tracing shutdown failed", "error", err)
		}
	})
	slog.SetDefault(p.logger)
	logSecretDeprecations(p.logger, cfg)

	bus, closeBus := newHookBus(p.logger)
	p.bus = bus
	p.onClose(closeBus)

	p.logger.Info("starting McHarbor", "version", appversion.Current(), "port", cfg.Port)
	return nil
}

// dbStatsOnce registers the pool collector once per process: the registry refuses a duplicate, which a
// second platform in one test binary (-count=2) would otherwise hit.
var dbStatsOnce sync.Once

// openDatabase builds encryption, opens and migrates the database and runs the boot-time
// sweeps that must finish before anything reads it.
func (p *platform) openDatabase() error {
	cfg, logger := p.cfg, p.logger
	// Load the configured master before the database opens: a database.json DSN sealed with it (v1)
	// must be opened first. No key is generated here: a fresh install generates one in unseal.Boot,
	// after the database opened, and a sealed install has none until it is unsealed (boot-key DSN).
	master, masterSource, err := encryption.LoadMaster(cfg.DataDir, cfg.EncryptionKey)
	if err != nil {
		logger.Error("failed to init encryption", "error", err)
		return errBoot
	}
	enc := encryption.NewSealed()
	if master != nil {
		err = enc.InstallMaster(master)
		clear(master)
		if err != nil {
			logger.Error("failed to init encryption", "error", err)
			return errBoot
		}
	}
	p.enc = enc
	// After a master change ENCRYPTION_KEY_PREVIOUS opens what the old master sealed: database.json
	// below, v1 values and the ring until it is re-wrapped. It must be set before dbconfig.Resolve.
	previous, err := encryptionkeys.PreviousMasterFromEnv()
	if err != nil {
		logger.Error("failed to read the previous encryption key", "error", err)
		return errBoot
	}
	if previous != nil {
		err = nil
		if !enc.Sealed() {
			err = enc.SetPreviousMaster(previous)
		}
		clear(previous)
		if err != nil {
			logger.Error("failed to load the previous encryption key", "error", err)
			return errBoot
		}
	}

	// Open database. Three sources, highest precedence first:
	// MCHARBOR_DB_DRIVER when it is set in the environment (which is how
	// every HA deployment has always configured this), then the encrypted
	// data/database.json the UI writes, then the built-in SQLite file.
	dbCfg, dbSource, err := dbconfig.Resolve(cfg, enc, demoBootDatabase)
	if err != nil {
		logger.Error("failed to resolve database configuration", "error", err)
		return errBoot
	}
	switch dbCfg.Driver {
	case db.DriverPostgres:
		dbCfg.DSN = sqldialect.PostgresDSN(dbCfg.DSN)
	case db.DriverMySQL:
		dbCfg.DSN = sqldialect.MySQLDSN(dbCfg.DSN)
	case db.DriverMSSQL:
		dbCfg.DSN = sqldialect.MSSQLDSN(dbCfg.DSN)
	}
	p.driverName = string(dbCfg.Driver)
	dbCfg.Wrap = instrumentedConnector
	database, err := db.Open(dbCfg)
	if err != nil {
		logger.Error("failed to open database", "error", err, "driver", p.driverName, "source", dbSource)
		return errBoot
	}
	p.database = database
	p.onClose(func() { closeutil.Report(db.Close(), "database") })
	logger.Info("database selected", "driver", p.driverName, "source", dbSource)
	dbStatsOnce.Do(func() { telemetry.RegisterDB(database, p.driverName) })

	// Run migrations (driver-aware: creates the right tracking
	// table for each backend and ports the embedded SQL files to
	// whichever database is active).
	if err := db.Migrate(database, db.Driver(p.driverName)); err != nil {
		logger.Error("failed to run migrations", "error", err)
		return errBoot
	}
	if p.driverName == string(db.DriverMySQL) {
		if err := sqldialect.LoadMySQLTimeColumns(context.Background(), database); err != nil {
			logger.Error("failed to read the DATETIME columns; RFC3339 timestamps will be refused", "error", err)
		}
	}
	// The seed writes RFC3339 timestamps, which MySQL refuses until its time columns are known.
	p.alertsService = alerts.NewService(database)
	if err := p.alertsService.SeedDefaultRules(context.Background()); err != nil {
		logger.Error("failed to seed the default disk alert rules", "error", err)
	}
	if err := p.alertsService.SeedSealedStorageRule(context.Background()); err != nil {
		logger.Error("failed to seed the sealed storage alert rule", "error", err)
	}
	alerts.WireHostFSThresholds(p.alertsService, metrics.SetHostFSThresholds)
	if err := metrics.SubscribeEnvironmentInvalidation(p.bus, alerts.DropAllStates); err != nil {
		logger.Error("failed to subscribe the environment invalidation", "error", err)
		return errBoot
	}

	// The key ring is loaded before any module mounts: module mounts and jobs encrypt and decrypt
	// (at-rest backfills, vault adoption), and the key check hashes with the ring's HMAC key. Its
	// tables come from a module migration, which db.Migrate has just applied.
	keyReloader := encryptionkeys.NewReloader(encryptionkeys.NewStore(database), enc, logger)
	enc.SetReloader(keyReloader.Trigger)
	p.addJob(encryptionkeys.ReloadJobKey, keyReloader)
	p.keyReloader = keyReloader

	// The seal decision runs after the MySQL time columns are known, because it writes timestamps,
	// and before the ring boots: a sealed node boots its ring after the unseal, through PostUnseal.
	gate, err := unseal.Boot(context.Background(), unseal.BootDeps{DB: database, Enc: enc, DataDir: cfg.DataDir,
		NodeID: cfg.NodeID, Secret: cfg.Secret, Driver: p.driverName, MasterSource: masterSource, Logger: logger, PostUnseal: p.bootKeyRing})
	if err != nil {
		logger.Error("failed to decide the vault seal state", "error", err)
		return errBoot
	}
	p.sealGate = gate
	if gate.Sealed() {
		gate.AutoUnseal(context.Background())
	} else if err := p.bootKeyRing(context.Background()); err != nil {
		return errBoot
	}

	// Username normalisation sweep. Must run AFTER migrations: SQL's
	// lower() (used by migration 132) is ASCII-only, while the
	// application's auth.NormalizeUsername is Unicode-aware, so a
	// non-ASCII uppercase username could survive the SQL migration
	// unchanged and then become unreachable at login. This sweep
	// closes that gap on every boot and is a no-op once every
	// username is already canonical. Fails startup loudly on a
	// genuine Unicode-fold collision between two existing accounts.
	if err := auth.NormalizeUsernamesSweep(database); err != nil {
		logger.Error("failed to normalise usernames", "error", err)
		return errBoot
	}

	// Seed the permission catalog. Migrations only insert the few
	// keys the seed ABAC policies reference; the full set (used by
	// the sidebar permission filter, the RBAC role editor, the
	// elevation request UI, etc.) lives in rbac.CatalogSeed and
	// must be upserted at startup. Idempotent — safe on every boot.
	if err := rbac.UpsertCatalog(database); err != nil {
		logger.Error("failed to seed permission catalog", "error", err)
		return errBoot
	}

	// Elect a leader for periodic singletons. On SQLite (single-
	// node) the coordinator is a no-op so every node runs every
	// tick — identical to the pre-HA behavior. On Postgres the
	// coordinator opens a long-lived connection that holds the
	// advisory lock for the lifetime of the process; releasing
	// the connection (process exit, network drop) releases the
	// lock so the other node can take over on the next tick.
	coord, err := coordinator.New(database, cfg.NodeID)
	if err != nil {
		logger.Error("failed to start coordinator", "error", err)
		return errBoot
	}
	p.coord = coord
	// While sealed, jobs that need stored secrets are nobody's turn here, and notifications wait.
	coord.AddEligibility(unseal.JobGate(p.sealGate))
	p.sealGate.OnSeal("coordinator.release", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, role := range unseal.HeldJobs() {
			if err := coord.Release(ctx, role); err != nil {
				logger.Warn("giving up a job lock after sealing failed; another node takes over when this one stops", "job", role, "error", err)
			}
		}
	})
	p.sealGate.OnUnseal("notify.delayed", notify.Delayed.Flush)
	p.onClose(func() { closeutil.Report(coord.Close(), "coordinator") })

	if system.RunningNatively() {
		// The container default is a Docker secret mount nothing creates on a native host.
		cfg.BackupEncryptionKeyFile = settings.ResolveBackupKeyFile(cfg.BackupEncryptionKeyFile, cfg.DataDir)
	}
	if cfg.BackupEncryptionKeyFile != "" {
		p.backupCrypto, err = backupcrypto.NewFromKeyFile(cfg.BackupEncryptionKeyFile)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				logger.Warn("backup encryption key file not found; container backups require a Docker secret", "path", cfg.BackupEncryptionKeyFile)
			} else {
				logger.Error("failed to init backup encryption", "error", err)
				return errBoot
			}
		} else {
			logger.Info("backup encryption enabled", "keyID", p.backupCrypto.KeyID())
			envredact.RegisterPinned(p.backupCrypto.KeyMaterialBase64())
		}
	}
	return nil
}

// bootKeyRing loads (or, on a fresh install, creates) the key ring under the installed master and runs
// the cluster key check; it runs at boot when the node is not sealed, and as the post-unseal step when
// it is. A node that generated its own key against a shared database would silently mis-decrypt every
// secret, so that case fails. Every failure is logged here.
func (p *platform) bootKeyRing(ctx context.Context) error {
	cfg, logger, database, enc := p.cfg, p.logger, p.database, p.enc
	resetKeyCheck := os.Getenv("MCHARBOR_RESET_KEY_CHECK") == "1"
	if err := p.keyReloader.Boot(ctx, func(ctx context.Context, allowReset bool) error {
		res, err := cluster.VerifyEncryptionKey(ctx, database, enc, resetKeyCheck && allowReset)
		if res.MigratedFromPrevious {
			logger.Warn("encryption key check matched ENCRYPTION_KEY_PREVIOUS and was moved to the new master key; values sealed with the previous key are re-encrypted once the key ring exists")
		}
		return err
	}); err != nil {
		if errors.Is(err, encryptionkeys.ErrMasterKeyMismatch) {
			logger.Error("refusing to start: the encryption key ring does not open with the configured master key", "error", err)
			return err
		}
		if errors.Is(err, encryptionkeys.ErrKeyRing) {
			logger.Error("the encryption key ring could not be loaded with this node's master key; every node needs the master key the ring was wrapped with", "error", err)
			return err
		}
		if errors.Is(err, cluster.ErrEncryptionKeyMismatch) && p.driverName != string(db.DriverSQLite) && cfg.EncryptionKey == "" && p.sealGate.State() == unseal.StateDisabled {
			logger.Error("this node's encryption key is not the one the shared database was written with; set the same master key on every node, as /run/secrets/mcharbor_master_key or ENCRYPTION_KEY_FILE (MCHARBOR_RESET_KEY_CHECK=1 accepts a deliberate key change)", "driver", p.driverName)
			return err
		}
		logger.Error("encryption key check failed; encrypted settings may be unreadable (MCHARBOR_RESET_KEY_CHECK=1 accepts a deliberate key change)", "error", err)
	}
	// database.json is read before the ring, so it stays v1 and moves to the new master by re-saving.
	if enc.HasPreviousMaster() && !dbconfig.BootKeyExists(cfg.DataDir) {
		if moved, err := dbconfig.ResealPrevious(cfg.DataDir, enc); err != nil {
			logger.Warn("re-sealing database.json with the new master key failed; keep ENCRYPTION_KEY_PREVIOUS set", "error", err)
		} else if moved {
			logger.Warn("database.json re-sealed with the new master key")
		}
	}
	return nil
}

// startCollectors builds the agent pool, the node link and the Docker pool, then builds
// the collectors and engines their modules start once every module has mounted.
func (p *platform) startCollectors() error {
	cfg, logger, database, coord := p.cfg, p.logger, p.database, p.coord
	p.agentPool = agent.NewAgentPool(logger)
	telemetry.RegisterAgentPool(p.agentPool.TelemetryStats)

	// Reset stale agent statuses — in-memory pool is empty on startup
	if _, err := database.ExecContext(context.Background(), "UPDATE environments SET agent_status = 'disconnected' WHERE agent_status = 'connected'"); err != nil {
		logger.Warn("failed to reset agent statuses", "error", err)
	}

	// The node-to-node agent link. On a single-node install nothing ever leaves this
	// process: every claim is this node's own and the routing transport delegates
	// straight to the local agent transport. A plugin trigger fire is offered to the
	// live peers the heartbeat registry knows.
	p.clusterRegistry = cluster.NewRegistry(database, coord.NodeID(), os.Getenv("MCHARBOR_ADVERTISE_URL"),
		func() int { return len(p.agentPool.List()) }, logger)
	p.nodeLink = nodelink.New(nodelink.NewOwners(database, cfg.NodeID, os.Getenv("MCHARBOR_ADVERTISE_URL")),
		nodelink.NewSigner(cfg.Secret), p.agentPool, logger, cluster.PeerSource(p.clusterRegistry))
	// Sessions and agent messages for an agent another node holds are relayed through
	// that node, and its pushed stats are read from there rather than re-pulled here.
	p.agentPool.SetRemoteResolver(p.nodeLink.RemoteAgent)

	p.dockerPool = docker.NewClientPool(database, p.agentPool, logger, dockerRelay(p.nodeLink), dockerCredentials(database, p.enc))
	p.onClose(p.dockerPool.Close)

	p.authSvc = auth.NewService(database, auth.WithAuthEnabled(!cfg.AuthDisable))
	// Self-heal installs whose first admin registered without a role
	// (Register once miscounted the __legacy_owner__ placeholder).
	if repaired, err := p.authSvc.RepairFirstAdminRole(); err != nil {
		logger.Warn("auth: first-admin role repair failed", "error", err)
	} else if repaired {
		logger.Info("auth: assigned Admin role to the sole existing user")
	}
	if cfg.AuthDisable {
		logger.Warn("authentication is disabled")
	}

	// One live stats cache for the whole process: the containers page in every
	// tab, the metrics endpoints and the collector share its sweeps, and agents
	// that can push feed it directly.
	p.statsHub = metrics.NewStatsHub(database, p.dockerPool, p.nodeLink.RemoteSnapshot)
	p.onClose(p.statsHub.Close)

	// The capacity sweep reads a remote host's filesystem through its agent.
	// Without the pool an agent environment reports no filesystem at all.
	p.metricsCollector = metrics.NewCollectorWithCoordinator(database, p.dockerPool, logger, coord, cfg.NodeID,
		metrics.WithStatsHub(p.statsHub), metrics.WithAgentPool(p.agentPool))
	p.addJob(metrics.CollectorJobKey, noCtx(p.metricsCollector.Start, p.metricsCollector.Stop))

	activityCollector := activity.NewCollector(database, p.dockerPool, logger, activity.WithBus(p.bus),
		activity.WithLeader(func(ctx context.Context) bool { return coord.LeaderOf(ctx, string(cluster.RoleActivityCollector)) }))
	p.addJob(activity.CollectorJobKey, noCtx(activityCollector.Start, activityCollector.Stop))

	// The container health/uptime history collector feeds the Health and Uptime cards on
	// the container detail Overview tab, which cannot be served from Docker alone:
	// State.Health.Log only ever holds the last five probes.
	healthCollector := containers.NewHealthCollectorWithCoordinator(database, p.dockerPool, logger, coord, cfg.NodeID)
	p.addJob(containers.HealthCollectorJobKey, noCtx(healthCollector.Start, healthCollector.Stop))

	// The agent counterpart costs no agent traffic: every fact it records is already
	// stamped on the pooled connection by the keepalive loop.
	agentHealthCollector := modAgent.NewHealthCollectorWithCoordinator(database, p.enc, p.agentPool, logger, coord, cfg.NodeID)
	p.addJob(modAgent.HealthCollectorJobKey, noCtx(agentHealthCollector.Start, agentHealthCollector.Stop))

	// ITSM, which needs the plugin runtime, fills the incident route later.
	p.incidentRoute = alertingc.NewIncidentRoute()
	alertsEngine := alerts.NewEngineWithCoordinator(database, p.enc, logger, alerts.NewEngineDeps(database, metrics.NewAlertSource(database, p.dockerPool, p.agentPool),
		containers.NewAlertSource(p.dockerPool, database), dockerinfo.NewAlertSource(p.dockerPool)), coord, cfg.NodeID,
		alerts.WithBus(p.bus), alerts.WithIncidents(p.incidentRoute))
	p.addJob(alerts.EngineJobKey, noCtx(alertsEngine.Start, alertsEngine.Stop))
	return nil
}

// buildSecurity builds audit and RBAC, the audit workers, the drift loop and auto-heal.
func (p *platform) buildSecurity() error {
	cfg, logger, database, coord, enc := p.cfg, p.logger, p.database, p.coord, p.enc
	p.auditLog = audit.NewLogger(database, cfg.Secret, audit.WithNodeID(cfg.NodeID))
	// The audit chain is keyed by MCHARBOR_SECRET, so the seal writes through it while sealed.
	p.sealGate.SetAuditor(context.Background(), p.auditLog)
	p.onClose(p.sealGate.Close)

	// Every denial RBAC decides is audited, and a burst is logged.
	p.rbacSvc = rbac.NewService(database,
		rbac.WithDeniedHooks(rbac.DefaultDeniedAuditHook(p.auditLog), func(r *http.Request, user *auth.User, perm rbac.Permission, recent int) {
			logger.Warn("repeated permission denials", "user", user.Username, "permission", perm, "path", r.URL.Path, "count", recent)
		}),
		rbac.WithABACDeniedHook(rbac.DefaultABACDeniedHook(p.auditLog)),
		// Each per-user deny an open break-glass session sets aside is audited.
		rbac.WithBreakGlassOverrideHook(rbac.DefaultBreakGlassOverrideHook(p.auditLog)))
	rbac.RegisterHostResourceTypes(database, p.dockerPool, logger)
	auditSvc := modAudit.NewService(database, enc, logger, cfg.Secret)
	// Audit log forwarding is a plugin family (logging-siem, logging-syslog). The host
	// keeps only the ticker and the HA leader election; the transports live in the
	// plugins. The service starts adapterless and the audit module hands it the runtime
	// at mount; ticks before then find nothing to do, as on a host with no logging plugin.
	p.auditLoggingSvc = modAudit.NewLoggingService(database, enc, nil)
	p.auditLogForwarder = modAudit.NewLogForwarderWorkerWithCoordinator(p.auditLoggingSvc, database, logger, coord, cfg.NodeID)
	p.addJob(modAudit.LogForwarderJobKey, withCtx(p.auditLogForwarder.Start, p.auditLogForwarder.Stop))
	auditHashVerifier := modAudit.NewHashVerifier(auditSvc, p.auditLog, logger, coord, cfg.NodeID)
	p.addJob(modAudit.HashVerifierJobKey, withCtx(auditHashVerifier.Start, auditHashVerifier.Stop))

	// Drift loop: records drift on desired states and audits each change. Rows in propose
	// or enforce mode are answered through the shared responder; the API mounts the same
	// one so an approval and enforcement take one path.
	reconcileStacks := stacks.NewService(database, p.dockerPool, cfg.DataDir, enc, stacks.WithDeployHub(p.deployHub))
	p.reconcileResponder = reconciler.NewResponder(database, enc, p.dockerPool, reconcileStacks.ComposeContent,
		reconciler.NewActuator(containers.NewReconcileActuator(containers.NewService(p.dockerPool, database, cfg.DataDir, enc)), stacks.NewReconcileStacks(reconcileStacks)), p.auditLog, logger)
	reconcileLoop := reconciler.NewLoop(p.reconcileResponder.Service, p.dockerPool, stacks.NewService(database, p.dockerPool, cfg.DataDir, enc, stacks.WithDeployHub(p.deployHub)).ComposeContent, p.auditLog, logger, coord, cfg.ReconcileInterval,
		reconciler.WithResponder(p.reconcileResponder), reconciler.WithSources(reconciler.NewSourceSyncer(database, enc, git.NewService(database, enc), p.auditLog, logger)))
	p.addJob(reconciler.DriftLoopJobKey, withCtx(reconcileLoop.Start, reconcileLoop.Stop))

	// The service is shared with the HTTP handlers so the in-memory preference state
	// survives the lifetime of the process.
	autohealSvc := autoheal.NewService(p.dockerPool, database)
	autohealEngine := autoheal.NewEngineWithCoordinator(database, enc, logger, autohealSvc, p.auditLog, coord, cfg.NodeID)
	p.addJob(autoheal.EngineJobKey, noCtx(autohealEngine.Start, autohealEngine.Stop))

	p.app = router.NewAppDeps(cfg, database, p.dockerPool, p.agentPool, p.authSvc, p.rbacSvc, p.auditLog, enc, p.backupCrypto, logger)

	// Core web push: the on-call PWA's delivery path, fed by alert dispatch.
	p.pushSvc = push.NewService(database, enc, p.rbacSvc, logger, cfg.PushContact)
	p.addJob(push.DeliveryJobKey, withCtx(p.pushSvc.Start, p.pushSvc.Stop))
	// Subscribed here, not at the job's start: Notify only enqueues, and the subscription
	// must exist before the alert engine (another module's job) can publish.
	if err := p.pushSvc.SubscribeAlerts(p.bus); err != nil {
		logger.Error("failed to subscribe push to alert notices", "error", err)
		return errBoot
	}
	p.app.StatsHub = p.statsHub
	// Pushed history records the host's own CPU and memory, like the pull path.
	p.app.StatsPushSink = metrics.NewPushSink(p.statsHub, database, logger, metrics.WithHostReader(p.metricsCollector.HostReader()))
	p.app.NodeLink = p.nodeLink
	nodeLinkCtx, nodeLinkCancel := context.WithCancel(context.Background())
	p.onClose(nodeLinkCancel)
	p.onClose(p.nodeLink.CloseStreams)
	p.nodeLink.StartLeaseRenewal(nodeLinkCtx)
	p.nodeLink.StartProbeLoop(nodeLinkCtx)
	p.nodeLink.StartNonceSweep(nodeLinkCtx)
	p.startClusterBridge()
	p.app.RegisterBackgroundContext(context.Background())

	// A malformed MCHARBOR_TRUSTED_PROXY_CIDRS is fatal rather than ignored: an operator
	// who mistypes their proxy's CIDR would otherwise get a server that silently
	// attributes every request to the proxy. Both must be set before router.New builds
	// the middleware chain; httpx.ClientIP reads the same variable itself.
	clientAddresses, err := httpx.NewClientAddressResolver(cfg.TrustedProxyCIDRs)
	if err != nil {
		logger.Error("invalid trusted proxy configuration", "error", err)
		return errBoot
	}
	if clientAddresses.TrustsAnything() {
		logger.Info("trusting forwarding headers from configured proxies", "cidrs", cfg.TrustedProxyCIDRs)
	}
	p.app.ResolveClientAddress = func(r *http.Request) (string, string, string) {
		addr := clientAddresses.Resolve(r)
		return addr.PeerIP, addr.ClientIP, addr.Source
	}

	apiKeyUsageRecorder := apikeys.NewUsageRecorder(database, logger)
	p.addJob(apikeys.UsageRecorderJobKey, withCtx(apiKeyUsageRecorder.Start, apiKeyUsageRecorder.Stop))
	p.app.APIKeyUsage = apiKeyUsageRecorder
	return nil
}

// clusterRoles is the canonical set of coordinator-run roles the cluster status endpoint
// reports leadership for; a new coordinator-run job adds its role here.
var clusterRoles = []cluster.SingletonRole{
	cluster.RoleScheduler,
	cluster.RoleMetricsCollector,
	cluster.RoleGitOpsScheduler,
	cluster.RoleAlertsEngine,
	cluster.RoleAutohealEngine,
	cluster.RoleAuditLogForwarder,
	cluster.RoleWorkflowTrigger,
	cluster.RoleEnvironmentAutomation,
	cluster.RoleSCIMPoller,
	cluster.RoleSelfUpdateChecker,
	cluster.RoleAuditPruner,
	cluster.RoleAuditHashVerifier,
	cluster.RoleClockDriftChecker,
	cluster.RoleAPIKeyUsagePruner,
	cluster.RoleAgentHealthCollector,
	cluster.RoleContainerHealthCollector,
	cluster.RoleReconciler,
	cluster.RoleIncidents,
	cluster.RoleITSM,
	cluster.RoleLicenseSampler,
	cluster.RoleLicenseCheckIn,
	cluster.RoleInstanceBackupScheduler,
	cluster.RoleActivityCollector,
	cluster.RoleHostUpdateScheduler,
	cluster.RoleBackupRecovery,
	cluster.RoleEnvironmentFailsafe,
	cluster.RoleCompliancePacks,
	cluster.RoleRunbookAutomation,
	cluster.RoleSignInHistoryPruner,
}

// buildCluster builds the cluster service, the heartbeat registry and the HA controller.
// Both start here rather than in the cluster module: the node link's peer source reads the
// registry, and the HA controller must hold its standby decision before any module job
// starts, which no single position in the module plan can guarantee.
func (p *platform) buildCluster() error {
	cfg, logger := p.cfg, p.logger
	p.clusterSvc = cluster.NewService(p.database, p.coord, logger, clusterRoles,
		cluster.WithKeyHasher(p.enc), cluster.WithRegistry(p.clusterRegistry), cluster.WithNodeLink(p.nodeLink),
		cluster.WithSecretConfigured(cfg.SecretOrigin.Kind != keymaterial.KindNone), cluster.WithKeyPinned(strings.TrimSpace(cfg.EncryptionKey) != ""),
		cluster.WithBackupKeyLoaded(p.backupCrypto != nil))
	p.clusterRegistry.Start(context.Background())
	p.onClose(p.clusterRegistry.Stop)
	haMode, _ := cluster.ResolveHAMode(os.Getenv("MCHARBOR_HA_MODE"))
	// The link requires TLS to every peer in every mode (nodelink.New), because peer mode
	// forwards Docker calls and trigger fires between nodes just as active/active does.
	if nodelink.IsPlaintextURL(p.nodeLink.Owners().AdvertiseURL()) && !nodelink.PlaintextAllowed() {
		logger.Error("MCHARBOR_ADVERTISE_URL is plain http: other nodes will refuse to send node-to-node calls here; use https, or set " + nodelink.EnvAllowHTTP + "=1 on every node for a trusted private network")
	}
	if haMode == cluster.ModeActiveActive {
		logger.Info("MCHARBOR_HA_MODE=active-active: Docker API calls and terminal, console and host-log sessions for an agent held by another node are relayed to it, see /api/cluster/readiness?target=active-active")
	}
	if haMode == cluster.ModeActivePassive && p.driverName == string(db.DriverSQLite) {
		logger.Error("MCHARBOR_HA_MODE=active-passive needs PostgreSQL, MySQL/MariaDB or SQL Server; SQLite cannot be shared between nodes")
		return errBoot
	}
	auditLog := p.auditLog
	p.haController = cluster.NewHAController(haMode, p.coord, p.clusterRegistry, p.database, func(action, nodeID, details string) {
		auditLog.Log(nil, audit.Entry{Action: action, Severity: "warning", EntityType: "cluster_node", EntityID: nodeID, EntityName: nodeID, Details: details})
	}, logger)
	p.haController.Start(context.Background())
	p.onClose(p.haController.Stop)
	return nil
}

// startBackups builds the container backup service and its background job, which the
// container backup module starts. The relink subscription is made here so it exists before
// the activity collector (another module's job) can publish a container event.
func (p *platform) startBackups() error {
	cfg, logger, database, coord := p.cfg, p.logger, p.database, p.coord
	p.containerBackupSvc = containerbackups.NewService(database, p.dockerPool, cfg.DataDir, p.backupCrypto, p.enc, logger)
	// A recreated container gets a new id under its old name; relinking on the
	// event keeps its backups and restores attached without opening the page.
	if err := containerbackups.SubscribeRelink(p.bus, p.containerBackupSvc, logger); err != nil {
		logger.Error("failed to subscribe the container backup relink", "error", err)
		return errBoot
	}
	p.addJob(containerbackups.SchedulerJobKey, containerbackups.BackgroundJob(p.containerBackupSvc, database, cfg.DataDir, coord, cfg.NodeID, logger))
	return nil
}
