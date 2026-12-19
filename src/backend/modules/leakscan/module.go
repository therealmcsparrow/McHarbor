// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package leakscan finds vault secret values where they should not be: pasted into a compose file
// or env var, printed in a log, baked into a build. It matches keyed fingerprints and keeps no
// plaintext or snippet anywhere.
package leakscan

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// leaderRole is the coordinator role whose holder runs the scheduled scans.
const leaderRole = "leakscan-runner"

// init registers the module. It provides the findings reader the alerts module reads; the scans
// run on the elected node, on the stored schedule.
func init() {
	module.Register(module.New("leakscan", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Optional(r, coordc.Key)
		module.Provide(r, leakscanc.FindingsKey)
		var (
			sched  *scheduler
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			var leader func(context.Context) bool
			if coord, ok := module.Lookup(s, coordc.Key); ok && coord != nil {
				leader = func(ctx context.Context) bool { return coord.LeaderOf(ctx, leaderRole) }
			}
			store := NewStore(app.DB)
			vault := coresecrets.NewService(app.DB, app.Encryption, app.RBACService.DenyAware())
			scanner := NewScanner(store, vault, app.Logger)
			scanner.leader = leader
			svc := NewService(app.DB, store, scanner, vault, app.RBACService.DenyAware())
			Mount(app, NewHandler(app, svc, scanner)) //nolint:contextcheck // a run-now scan takes its lifetime from app's background context, which outlives the boot ctx
			sched = &scheduler{store: store, scanner: scanner, logger: app.Logger}
			if app.AuditLog != nil {
				sched.audit = app.AuditLog.RecordContext
			}
			return module.Set[leakscanc.FindingsReader](s, leakscanc.FindingsKey, svc)
		})
		r.OnStart(func(boot context.Context) error {
			if sched == nil {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			if err := sched.store.AbandonRunning(ctx); err != nil {
				sched.logger.Warn("leakscan: closing abandoned runs failed", "error", err)
			}
			sched.start(ctx)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			if sched != nil {
				sched.wg.Wait()
			}
			return nil
		})
		return nil
	}))
}

// schedulerTick is how often the leader looks for queued runs (Run now from any node) and the cron.
const schedulerTick = 15 * time.Second

// scheduler queues a scan on each minute the stored cron selects and runs the queue, on the
// leader only. A follower does nothing: its Run now requests wait in the queue for the leader.
type scheduler struct {
	store   *Store
	scanner *Scanner
	logger  *slog.Logger
	// audit records the scheduled run's start, as the handler does for Run now; nil records nothing.
	audit     func(ctx context.Context, userID, username string, e audit.Entry) error
	lastFired time.Time
	wg        sync.WaitGroup
}

func (s *scheduler) start(ctx context.Context) {
	s.wg.Add(1)
	// goroutine lifecycle: ends when OnStop cancels ctx; OnStop waits on wg.
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(schedulerTick)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.tick(ctx, now)
			}
		}
	}()
}

// tick queues a scheduled scan when the cron selects this minute (once per minute), then runs
// the queue. Both happen only when this node leads.
func (s *scheduler) tick(ctx context.Context, now time.Time) {
	if !s.scanner.IsLeader(ctx) {
		return
	}
	minute := now.In(time.Local).Truncate(time.Minute)
	cron, err := s.store.Cron(ctx)
	if err != nil {
		s.logger.Error("leakscan: reading the schedule failed", "error", err)
	} else if cronspec.Matches(cron, minute) && !minute.Equal(s.lastFired) {
		s.lastFired = minute
		id, err := s.scanner.Request(ctx, "schedule", "")
		if err != nil {
			s.logger.Error("leakscan: queueing the scheduled scan failed", "error", err)
		} else if s.audit != nil {
			if err := s.audit(ctx, "system", "system", audit.Entry{Action: "leakscan.run_started", Severity: "info",
				EntityType: "leakscan_run", EntityID: id, Details: "trigger=schedule"}); err != nil {
				s.logger.Warn("leakscan: auditing the scheduled scan failed", "error", err)
			}
		}
	}
	s.scanner.Drain(ctx)
}
