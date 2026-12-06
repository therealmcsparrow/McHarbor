// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// recoveryEvery is how often the job reconciles open moves and sweeps due deletes (§ 8.3).
const recoveryEvery = 30 * time.Second

// LeaderLease is the coordinator lease whose holder drives the local environment's moves.
const LeaderLease = "data-root-mover"

// RecoveryJobKey carries the move recovery job; the dataroot.move module builds it and the job
// module registered below starts it once every module has mounted.
var RecoveryJobKey = module.NewKey[module.Job]("dataroot.recovery")

func init() { module.Register(module.RunJob("dataroot.recovery", RecoveryJobKey)) }

// recoveryJob resumes moves after a restart or a reconnect and deletes old copies whose grace
// ended. Each node acts only on the environments it drives, so two nodes never drive one move.
type recoveryJob struct {
	svc    *Service
	every  time.Duration
	stop   chan struct{}
	once   sync.Once
	wg     sync.WaitGroup
	cancel context.CancelFunc
}

func newRecoveryJob(svc *Service) *recoveryJob {
	return &recoveryJob{svc: svc, every: recoveryEvery, stop: make(chan struct{})}
}

// Start runs one reconcile at once and then every 30 s; demo mode runs nothing, since its
// environments are fakes and a move there would reach no real host.
func (j *recoveryJob) Start(ctx context.Context) error {
	if j.svc.demo() {
		return nil
	}
	// The loop outlives the start-up context; Stop cancels it, which also ends a sweep mid-delete.
	base, cancel := context.WithCancel(context.WithoutCancel(ctx))
	j.cancel = cancel
	j.wg.Add(1)
	go func() { // goroutine lifecycle: ends when Stop closes j.stop
		defer j.wg.Done()
		t := time.NewTicker(j.every)
		defer t.Stop()
		for {
			j.svc.Reconcile(base)
			select {
			case <-j.stop:
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

// Stop ends the loop and every drive and delete the engine runs.
func (j *recoveryJob) Stop(context.Context) error {
	j.once.Do(func() { close(j.stop) })
	if j.cancel != nil {
		j.cancel()
	}
	j.svc.engine.cancel()
	j.wg.Wait()
	j.svc.engine.Stop()
	return nil
}

// Reconcile drives every running move on an environment this node drives and sweeps the old
// copies that are due; demo mode does nothing.
func (s *Service) Reconcile(ctx context.Context) { s.reconcileEnv(ctx, "") }

// reconcileEnv is Reconcile limited to envID, or every environment when envID is empty.
func (s *Service) reconcileEnv(ctx context.Context, envID string) {
	if s.demo() {
		return
	}
	moves, err := s.moves.OpenMoves(ctx)
	if err != nil {
		s.logger.Warn("dataroot: listing open moves failed", "error", err)
		return
	}
	for _, m := range moves {
		if (envID == "" || m.EnvironmentID == envID) && m.State == MoveRunning && s.drives(ctx, m.EnvironmentID) {
			s.engine.Kick(m.ID)
		}
	}
	if err := s.engine.sweepEnv(ctx, envID); err != nil {
		s.logger.Warn("dataroot: sweeping old copies failed", "env", envID, "error", err)
	}
}

// FollowConnections runs an environment's recovery as soon as its agent connects, so a move an
// outage paused resumes at once rather than at the next 30 s tick. Recovery runs off the bus
// worker, on the engine's lifetime, because a sweep may delete an old copy.
func (s *Service) FollowConnections(bus *hooks.Bus) error {
	_, err := hooks.Subscribe(bus, agentws.ConnectedEvent, func(ctx context.Context, ev agentws.Connected) {
		if _, remote := hooks.RemoteOrigin(ctx); remote || s.demo() || ev.EnvID == "" {
			return
		}
		if !s.engine.spawn(func(ctx context.Context) { s.reconcileEnv(ctx, ev.EnvID) }) {
			s.logger.Debug("dataroot: engine stopped; recovery on connect skipped", "env", ev.EnvID)
		}
	})
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", agentws.ConnectedEvent.Name(), err)
	}
	return nil
}
