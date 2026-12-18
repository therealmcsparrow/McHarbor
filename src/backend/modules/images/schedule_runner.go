// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// scheduleRunTimeout bounds one environment's cleanup, however many images it holds.
const scheduleRunTimeout = 15 * time.Minute

// auditRecorder is the part of *audit.Logger a scheduled run writes to.
type auditRecorder interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

// ScheduleRunner runs the cleanup schedules that are due, once a minute, on the leader node.
type ScheduleRunner struct {
	store  *ScheduleStore
	svc    *Service
	audit  auditRecorder
	leader func(ctx context.Context) bool
	logger *slog.Logger
	now    func() time.Time

	mu      sync.Mutex
	running map[string]bool
	wg      sync.WaitGroup
}

// NewScheduleRunner builds a runner; recorder and leader may be nil.
func NewScheduleRunner(store *ScheduleStore, svc *Service, recorder auditRecorder, leader func(ctx context.Context) bool, logger *slog.Logger) *ScheduleRunner {
	if logger == nil {
		logger = slog.Default()
	}
	return &ScheduleRunner{
		store: store, svc: svc, audit: recorder, leader: leader, logger: logger,
		now: func() time.Time { return time.Now().UTC() }, running: map[string]bool{},
	}
}

// Start ticks once a minute until ctx ends.
func (r *ScheduleRunner) Start(ctx context.Context) {
	r.wg.Add(1)
	go func() { // goroutine lifecycle: exits when ctx (the module's lifetime context) is cancelled
		defer r.wg.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.Tick(ctx)
			}
		}
	}()
}

// Wait blocks until the loop and every run it started have finished.
func (r *ScheduleRunner) Wait() { r.wg.Wait() }

// Tick starts every due schedule, never in demo mode (nothing there may reach a daemon)
// and never on a follower node.
func (r *ScheduleRunner) Tick(ctx context.Context) {
	if coredemo.Active() || (r.leader != nil && !r.leader(ctx)) {
		return
	}
	now := r.now()
	due, err := r.store.due(ctx, now)
	if err != nil {
		r.logger.Warn("image cleanup: listing due schedules failed", "error", err)
		return
	}
	for _, s := range due {
		claimed, err := r.store.claim(ctx, s, now)
		if err != nil {
			r.logger.Warn("image cleanup: claiming a run failed", "env", s.EnvironmentID, "error", err)
			continue
		}
		if !claimed {
			continue
		}
		r.mu.Lock()
		busy := r.running[s.ID]
		r.running[s.ID] = true
		r.mu.Unlock()
		if busy {
			continue
		}
		r.wg.Add(1)
		go func() { // goroutine lifecycle: bounded by scheduleRunTimeout and the module context; Wait joins it
			defer r.wg.Done()
			defer func() {
				r.mu.Lock()
				delete(r.running, s.ID)
				r.mu.Unlock()
			}()
			r.run(ctx, s)
		}()
	}
}

// run prunes one environment as its schedule says and records and audits what happened.
func (r *ScheduleRunner) run(ctx context.Context, s CleanupSchedule) {
	runCtx, cancel := context.WithTimeout(ctx, scheduleRunTimeout)
	defer cancel()
	started := r.now()

	// The run time was already claimed, so a held run is not made up later.
	if heldForMaintenance(ctx, s.EnvironmentID) {
		if err := r.store.record(context.WithoutCancel(ctx), s.ID, started, CleanupResult{Skipped: skippedMaintenance}); err != nil {
			r.logger.Warn("image cleanup: recording the skipped run failed", "env", s.EnvironmentID, "error", err)
		}
		return
	}

	var result CleanupResult
	restoreFailures := 0
	outcome, err := r.svc.Prune(runCtx, s.EnvironmentID, s.options())
	if err != nil {
		r.logger.Warn("image cleanup: scheduled prune failed", "env", s.EnvironmentID, "error", err)
		result.Error = redact.ErrorDetail(err.Error())
	} else {
		result = CleanupResult{Removed: len(outcome.Candidates), BytesFreed: outcome.SpaceReclaimed, Errors: outcome.Errors}
		restoreFailures = outcome.RestoreFailures
	}

	bg := context.WithoutCancel(ctx)
	if err := r.store.record(bg, s.ID, started, result); err != nil {
		r.logger.Warn("image cleanup: recording the result failed", "env", s.EnvironmentID, "error", err)
	}
	if r.audit == nil {
		return
	}
	severity := "info"
	if result.Error != "" || len(result.Errors) > 0 || restoreFailures > 0 {
		severity = "warning"
	}
	if err := r.audit.RecordContext(bg, "system", "system", audit.Entry{
		Action: "images.prune_scheduled", Severity: severity, EntityType: "image", EnvironmentID: s.EnvironmentID,
		Details: fmt.Sprintf("removed %d images, freed %d bytes, %d refused%s", result.Removed, result.BytesFreed, len(result.Errors), restoreNote(restoreFailures)),
	}); err != nil {
		r.logger.Warn("image cleanup: audit failed", "env", s.EnvironmentID, "error", err)
	}
}
