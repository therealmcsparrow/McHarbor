// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Guest availability history.
//
// The host keeps the spans; this plugin only says what each guest is doing. It reaches the
// host's recorder by asserting availabilityRecorder on its Lifecycle handle, an interface
// declared here with builtin types only, so no shared package and no built .so changes.
// vmSubjectType must match the availability-source capability in plugin.yaml.
//
// The state comes from the guest rows the reconciler and the agent events already keep
// current, so the feed never asks an agent anything.

const (
	vmSubjectType = "vm"
	// vmScope is the subject-id prefix every guest id carries; the host requires a scope to
	// end in a slash and closes only the spans under it.
	vmScope              = "vm/"
	availabilityInterval = time.Minute
	availabilityTimeout  = 30 * time.Second
	// availabilityRefresh re-sends every guest even when nothing changed, so a host that
	// restarted or changed leader converges without waiting for the next transition.
	availabilityRefresh = 10 * time.Minute
)

// availabilityRecorder is the host's recorder as this plugin sees it.
type availabilityRecorder interface {
	AvailabilityActive() bool
	RecordAvailability(ctx context.Context, environmentID, subjectType, subjectID, subjectName, groupKey, status, detail string, at time.Time) error
	ReconcileAvailability(ctx context.Context, environmentID, subjectType, scope string, present []string, at time.Time) error
	MarkAvailabilityUnknown(ctx context.Context, environmentID, subjectType, scope, detail string, at time.Time) error
	ReconcileAvailabilityScopes(ctx context.Context, subjectType string, live map[string][]string, at time.Time) error
}

// availabilityRecorderOf finds the recorder on the Lifecycle handle; false on a host that
// predates it, where the feed simply stays off.
func availabilityRecorderOf(h plugin.LifecycleHandle) (availabilityRecorder, bool) {
	if h == nil {
		return nil, false
	}
	rec, ok := h.(availabilityRecorder)
	return rec, ok
}

// vmAvailability maps a guest's stored state onto the host's four statuses, with the
// state itself as the detail. skip is true for a guest being deleted, which is not a
// serving subject; the reconcile closes its span.
func vmAvailability(state string) (status, detail string, skip bool) {
	switch state {
	case StateRunning:
		return "up", state, false
	case StatePaused, StateStopping, StateMigrating:
		return "degraded", state, false
	case StateStopped, StateDefined, StateCrashed:
		return "down", state, false
	case StateDeleting:
		return "", "", true
	}
	return "unknown", StateUnknown, false
}

// availabilityGuests lists the guests the feed reports on.
type availabilityGuests func(ctx context.Context) ([]VM, error)

// availabilityFeed reports guest state to the host once per change.
type availabilityFeed struct {
	rec    availabilityRecorder
	guests availabilityGuests
	logger pluginLogger
	now    func() time.Time

	mu     sync.Mutex
	last   map[string]string
	synced time.Time

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newAvailabilityFeed(rec availabilityRecorder, guests availabilityGuests, logger pluginLogger) *availabilityFeed {
	return &availabilityFeed{rec: rec, guests: guests, logger: logger, now: time.Now, last: map[string]string{}}
}

// tick runs one pass. A node that is not the recording leader forgets what it sent, so it
// reports everything again if it becomes the leader later. Only changed guests are sent,
// except on the refresh pass, which also closes the spans of guests that vanished.
func (f *availabilityFeed) tick(ctx context.Context) {
	if f == nil || f.rec == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.rec.AvailabilityActive() {
		f.last = map[string]string{}
		f.synced = time.Time{}
		return
	}
	ctx, cancel := context.WithTimeout(ctx, availabilityTimeout)
	defer cancel()
	list, err := f.guests(ctx)
	if err != nil {
		f.logger.Debug("kvm: availability feed cannot list guests", "error", err)
		return
	}
	at := f.now()
	full := f.synced.IsZero() || at.Sub(f.synced) >= availabilityRefresh
	seen := map[string]string{}
	present := map[string][]string{}
	for i := range list {
		vm := &list[i]
		status, detail, skip := vmAvailability(vm.State)
		if skip || vm.EnvironmentID == "" {
			continue
		}
		id := vmScope + vm.ID
		sig := vm.EnvironmentID + "|" + vm.Name + "|" + status + "|" + detail
		seen[id] = sig
		present[vm.EnvironmentID] = append(present[vm.EnvironmentID], id)
		if !full && f.last[id] == sig {
			continue
		}
		if err := f.rec.RecordAvailability(ctx, vm.EnvironmentID, vmSubjectType, id, vm.Name, "", status, detail, at); err != nil {
			f.logger.Debug("kvm: availability report failed", "error", err, "vm", vm.ID)
			delete(seen, id)
		}
	}
	if full {
		f.reconcile(ctx, present, at)
		f.synced = at
	}
	f.last = seen
}

// reconcile closes the spans of guests that are gone, per environment, and of every
// environment that no longer has a guest.
func (f *availabilityFeed) reconcile(ctx context.Context, present map[string][]string, at time.Time) {
	live := map[string][]string{}
	for env, ids := range present {
		live[env] = []string{vmScope}
		if err := f.rec.ReconcileAvailability(ctx, env, vmSubjectType, vmScope, ids, at); err != nil {
			f.logger.Debug("kvm: closing removed guests failed", "error", err, "env", env)
		}
	}
	if err := f.rec.ReconcileAvailabilityScopes(ctx, vmSubjectType, live, at); err != nil {
		f.logger.Debug("kvm: closing guests of removed hosts failed", "error", err)
	}
}

func (p *KVMPlugin) startAvailabilityFeed() {
	rec, ok := availabilityRecorderOf(p.host.Lifecycle)
	if !ok || p.svc == nil {
		p.logger.Info("kvm: host has no availability recorder; guest availability history inactive")
		return
	}
	guests := func(ctx context.Context) ([]VM, error) {
		ctx, cancel := context.WithTimeout(ctx, availabilityTimeout)
		defer cancel()
		return p.svc.List(ctx, "", false)
	}
	f := newAvailabilityFeed(rec, guests, p.logger)
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	p.availability = f
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			f.tick(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(availabilityInterval):
			}
		}
	}()
}

func (p *KVMPlugin) stopAvailabilityFeed() {
	if p.availability == nil {
		return
	}
	p.availability.cancel()
	p.availability.wg.Wait()
	p.availability = nil
}
