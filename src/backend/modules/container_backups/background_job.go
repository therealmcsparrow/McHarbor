// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// backupRecoveryRole is cluster.RoleBackupRecovery, spelled here because this module does
// not import the cluster module.
const backupRecoveryRole = "container-backup-recovery"

// recoveryScanInterval pairs with backupRunProgressStaleAfter (2 minutes), so a run whose
// agent dropped mid-backup stops showing as running within one scan of going stale.
const recoveryScanInterval = 30 * time.Second

// SchedulerJobKey carries BackgroundJob; the platform builds it, and this module starts it
// once every module has mounted and stops it before the pools it reads close.
var SchedulerJobKey = module.NewKey[module.Job]("container_backups.scheduler")

// init registers the job module, so deleting this package also stops the scheduler.
func init() { module.Register(module.RunJob("container_backups.scheduler", SchedulerJobKey)) }

// BackgroundJob is the module's background work: recovering runs that stopped reporting
// progress at boot and every 30 s, the plan scheduler (never in demo mode), and the temp sweeper.
func BackgroundJob(svc *Service, database *sql.DB, dataDir string, coord coordc.Leader, nodeID string, logger *slog.Logger) module.Job {
	var cancel context.CancelFunc = func() {}
	return module.JobFuncs{
		StartFunc: func(boot context.Context) error {
			if err := svc.RecoverAbandonedRuns(boot, "", ""); err != nil {
				logger.Warn("container backup abandoned run recovery failed", "error", err)
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			StartTempSweeper(ctx, database, dataDir, logger)
			if !coredemo.Active() {
				// goroutine lifecycle: Start returns when StopFunc cancels ctx.
				go NewSchedulerWithCoordinator(svc, logger, coord, nodeID).Start(ctx)
			}
			// goroutine lifecycle: ends when StopFunc cancels ctx.
			go recoverStaleRuns(ctx, svc, coord, logger, recoveryScanInterval)
			return nil
		},
		StopFunc: func(context.Context) error {
			cancel()
			return nil
		},
	}
}

// recoverStaleRuns scans every interval, on the elected node only, for backup runs that
// stopped updating progress (an agent disconnect mid-backup), so the UI does not show
// stale "running" rows for minutes.
func recoverStaleRuns(ctx context.Context, svc *Service, coord coordc.Leader, logger *slog.Logger, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !coord.LeaderOf(ctx, backupRecoveryRole) {
				continue
			}
			recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), docker.CallTimeout)
			if err := svc.RecoverAbandonedRuns(recoveryCtx, "", ""); err != nil {
				logger.Warn("container backup recovery scan failed", "error", err)
			}
			cancel()
		}
	}
}
