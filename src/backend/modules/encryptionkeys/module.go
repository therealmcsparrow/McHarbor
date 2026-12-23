// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/contracts/keyring"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// ReloadJobKey carries the ring Reloader; the platform builds it while opening the database,
// because the ring must be loaded before any module mounts, and this module starts and stops it.
var ReloadJobKey = module.NewKey[module.Job]("encryptionkeys.reload")

// RingKey carries the same Reloader as ReloadJobKey, typed, so the status route reads its state and
// the switch drives it without asserting the job's concrete type.
var RingKey = module.NewKey[*Reloader]("encryptionkeys.ring")

// SwitcherKey carries the operator's switch to the key ring, for the route and CLI that offer it.
var SwitcherKey = module.NewKey[*Switcher]("encryptionkeys.switcher")

// init registers the module: it runs the 30 s ring reload and the background re-encryption
// worker, which resumes an unfinished run when it starts, and mounts the encryption routes.
func init() {
	module.Register(module.New("encryptionkeys", func(r module.Registrar) error {
		module.Require(r, ReloadJobKey)
		module.Require(r, RingKey)
		module.Require(r, router.AppKey)
		module.Require(r, coordc.Key)
		module.Optional(r, ibc.Key)
		module.Optional(r, fingerprints.Key)
		module.Optional(r, unseal.ControllerKey)
		module.Optional(r, clusterc.Key)
		module.Provide(r, SwitcherKey)
		module.Provide(r, keyring.Key)
		var reload module.Job
		var rekeyer *Rekeyer
		var ring *Reloader
		var switcher *Switcher
		var app *router.AppDeps
		var master *MasterChanger
		var following chan struct{}
		stopFollowing := func() {}
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			reload = module.Need(s, ReloadJobKey, &err)
			ring = module.Need(s, RingKey, &err)
			app = module.Need(s, router.AppKey, &err)
			leader := module.Need(s, coordc.Key, &err)
			if err != nil {
				return err
			}
			// Absent when the instance-backup module is not built in; only "back up and switch" needs it.
			backup, _ := module.Lookup(s, ibc.Key)
			// The agent and SCIM modules add their counters to this registry when they mount, after this
			// module; it is read per request. Absent or empty, the status reports no legacy counts.
			counters, _ := module.Lookup(s, fingerprints.Key)
			if reload == nil {
				return module.ErrNilJob
			}
			if app == nil || app.DB == nil || app.Encryption == nil {
				return module.Set[keyring.Ring](s, keyring.Key, NewRingContract(nil, ring, nil, nil))
			}
			var reloadRing func(context.Context) error
			if ring != nil {
				reloadRing = ring.Reload
			}
			rekeyer = NewRekeyer(NewStore(app.DB), app.DB, app.Encryption, app.Logger, leader, reloadRing)
			switcher = NewSwitcher(ring, rekeyer, app, backup)
			dataDir := ""
			if app.Config != nil {
				dataDir = app.Config.DataDir
			}
			cluster, _ := module.Lookup(s, clusterc.Key)
			control, _ := module.Lookup(s, unseal.ControllerKey)
			var svc *Service
			master = newMasterChanger(app, control, cluster, ring, rekeyer, func(ctx context.Context) (PreviousReport, error) { return svc.PreviousMasterReport(ctx) })
			svc = NewService(ServiceDeps{DB: app.DB, Enc: app.Encryption, Ring: ring, Rekeyer: rekeyer, Switcher: switcher, Master: master,
				DataDir: dataDir, MasterSource: MasterSourceOf(app.Config), Counters: counters.Counters, Movers: counters.Movers})
			refingerprint := func(ctx context.Context) {
				if err := svc.Refingerprint(ctx); err != nil {
					app.Logger.Warn("moving legacy fingerprints to the key ring failed; lookups still fall back to them", "error", err)
				}
			}
			rekeyer.onFinish = func(ctx context.Context, run *Run) {
				auditRunResult(ctx, app, run)
				refingerprint(ctx)
			}
			switcher.onSwitched = refingerprint
			Mount(app, NewHandler(app, svc))
			if err := module.Set[keyring.Ring](s, keyring.Key, NewRingContract(NewStore(app.DB), ring, rekeyer, svc.PreviousMasterReport)); err != nil {
				return err
			}
			return module.Set(s, SwitcherKey, switcher)
		})
		r.OnStart(func(ctx context.Context) error {
			if err := reload.Start(ctx); err != nil {
				return err
			}
			if rekeyer == nil {
				return nil
			}
			if err := rekeyer.Start(ctx); err != nil {
				return err
			}
			afterMasterChange(ctx, app, ring, rekeyer)
			if master == nil || coredemo.Active() {
				return nil
			}
			var follow context.Context
			follow, stopFollowing = context.WithCancel(context.WithoutCancel(ctx))
			following = make(chan struct{})
			// goroutine lifecycle: follows a waiting master key change until OnStop cancels it and waits.
			go func() {
				defer close(following)
				master.Run(follow)
			}()
			return nil
		})
		r.OnStop(func(ctx context.Context) error {
			stopFollowing()
			if following != nil {
				<-following
			}
			var errs []error
			if switcher != nil {
				errs = append(errs, switcher.Stop(ctx))
			}
			if rekeyer != nil {
				errs = append(errs, rekeyer.Stop(ctx))
			}
			errs = append(errs, reload.Stop(ctx))
			return errors.Join(errs...)
		})
		return nil
	}))
}

// newMasterChanger wires the master key change to this node, or returns nil without the vault seal's
// controller, whose lock and previous-master envelope it depends on.
func newMasterChanger(app *router.AppDeps, control *unseal.Controller, cluster clusterc.Provider, ring *Reloader, rekeyer *Rekeyer,
	previous func(context.Context) (PreviousReport, error)) *MasterChanger {
	if control == nil || ring == nil {
		return nil
	}
	d := MasterChangerDeps{DB: app.DB, Enc: app.Encryption, Ring: ring, Rekeyer: rekeyer, Control: control, Source: MasterSourceOf(app.Config),
		Previous: previous, Demo: coredemo.Active, Logger: app.Logger}
	if app.Config != nil {
		d.NodeID = app.Config.NodeID
	}
	if cluster != nil {
		d.Members = func(ctx context.Context) ([]clusterc.Instance, error) {
			if cluster.Info() == nil || cluster.Info().Membership() == nil {
				return nil, nil
			}
			return cluster.Info().Membership().List(ctx)
		}
	}
	d.Audit = func(ctx context.Context, e audit.Entry) {
		if app.AuditLog == nil {
			return
		}
		if err := app.AuditLog.RecordContext(ctx, "", "", e); err != nil {
			app.Logger.Warn("auditing the master key change failed", "action", e.Action, "error", err)
		}
	}
	d.Rewrapped = func(ctx context.Context) { afterMasterChange(ctx, app, ring, rekeyer) }
	return NewMasterChanger(d)
}

// Audit actions for a master change; both are recorded at warning severity.
const (
	// ActionMasterRewrap is a stored ring re-wrapped from the previous master at boot.
	ActionMasterRewrap = "encryption.master_rewrap"
	// ActionMasterChange is a first ring created while a previous master was set (upgrade and key
	// change in one boot, or the operator's switch after a key change).
	ActionMasterChange = "encryption.master_change"
)

// auditRunResult records a finished re-encryption run at warning severity, so its counts (and any
// failures) are on the audit trail and not only in the log.
func auditRunResult(ctx context.Context, app *router.AppDeps, run *Run) {
	if app == nil || app.AuditLog == nil || run == nil {
		return
	}
	entry := audit.Entry{Action: ActionReencrypt, Severity: "warning", EntityType: "encryption_rekey_run", EntityID: run.ID,
		Details: fmt.Sprintf("re-encryption run finished (reason=%s, done=%d, failed=%d, plugin_unconverted=%d, skipped_tables=%d)",
			run.Reason, run.Done, run.Failed, run.PluginUnconverted, run.SkippedTables)}
	if err := app.AuditLog.RecordContext(ctx, "", "", entry); err != nil {
		logger := app.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("auditing the re-encryption result failed", "run", run.ID, "error", err)
	}
}

// afterMasterChange audits a pending master change at warning severity and starts the sweep that
// moves old-master v1 values; boot and the first-ring switch both call it. Failures are logged.
func afterMasterChange(ctx context.Context, app *router.AppDeps, ring *Reloader, rekeyer *Rekeyer) {
	if ring == nil || app == nil {
		return
	}
	mc, ok := ring.TakeMasterChange()
	if !ok {
		return
	}
	logger := app.Logger
	if logger == nil {
		logger = slog.Default()
	}
	entry := audit.Entry{Action: ActionMasterRewrap, Severity: "warning", EntityType: "encryption_key",
		Details: fmt.Sprintf("key ring re-wrapped with the new master key (%d keys)", mc.Rewrapped)}
	if mc.Rewrapped == 0 {
		entry.Action = ActionMasterChange
		entry.Details = "first key ring created while ENCRYPTION_KEY_PREVIOUS is set; values sealed with the previous master key are re-encrypted"
	}
	if app.AuditLog != nil {
		if err := app.AuditLog.RecordContext(ctx, "", "", entry); err != nil {
			logger.Warn("auditing the master key change failed", "action", entry.Action, "error", err)
		}
	}
	if err := startMasterChangeRun(ctx, rekeyer); err != nil {
		logger.Warn("starting the re-encryption after a master key change failed; the next run covers it", "error", err)
	}
}
