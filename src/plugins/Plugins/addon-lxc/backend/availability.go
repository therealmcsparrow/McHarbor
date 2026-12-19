// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Container availability history.
//
// The host keeps the spans; this plugin only says what each container is doing. It reaches
// the host's recorder by asserting availabilityRecorder on its Lifecycle handle, an interface
// declared here with builtin types only, so no shared package and no built .so changes.
// lxcSubjectType must match the availability-source capability in plugin.yaml.
//
// The state comes from the container rows the agent frames and the lifecycle actions already
// keep current, and List folds an unreachable host into "unknown", so the feed never asks an
// agent anything.

const (
	lxcSubjectType = "lxc"
	// lxcScope is the subject-id prefix every container id carries; the host requires a scope
	// to end in a slash and closes only the spans under it.
	lxcScope             = "lxc/"
	availabilityInterval = time.Minute
	availabilityTimeout  = 30 * time.Second
	// availabilityRefresh re-sends every container even when nothing changed, so a host that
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

// lxcAvailability maps a container's stored state onto the host's four statuses, with the
// state itself as the detail.
func lxcAvailability(state string) (status, detail string) {
	switch state {
	case StateRunning:
		return "up", state
	case StateFrozen, StateStopping:
		return "degraded", state
	case StateStopped, StateDefined, StateCrashed:
		return "down", state
	}
	return "unknown", StateUnknown
}

// availabilityContainers lists the containers the feed reports on.
type availabilityContainers func(ctx context.Context) ([]Container, error)

// availabilityFeed reports container state to the host once per change.
type availabilityFeed struct {
	rec        availabilityRecorder
	containers availabilityContainers
	logger     pluginLogger
	now        func() time.Time

	mu     sync.Mutex
	last   map[string]string
	synced time.Time

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newAvailabilityFeed(rec availabilityRecorder, containers availabilityContainers, logger pluginLogger) *availabilityFeed {
	return &availabilityFeed{rec: rec, containers: containers, logger: logger, now: time.Now, last: map[string]string{}}
}

// tick runs one pass. A node that is not the recording leader forgets what it sent, so it
// reports everything again if it becomes the leader later. Only changed containers are
// sent, except on the refresh pass, which also closes the spans of containers that vanished.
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
	list, err := f.containers(ctx)
	if err != nil {
		f.logger.Debug("lxc: availability feed cannot list containers", "error", err)
		return
	}
	at := f.now()
	full := f.synced.IsZero() || at.Sub(f.synced) >= availabilityRefresh
	seen := map[string]string{}
	present := map[string][]string{}
	for i := range list {
		ct := &list[i]
		if ct.EnvironmentID == "" {
			continue
		}
		status, detail := lxcAvailability(ct.State)
		id := lxcScope + ct.ID
		sig := ct.EnvironmentID + "|" + ct.Name + "|" + status + "|" + detail
		seen[id] = sig
		present[ct.EnvironmentID] = append(present[ct.EnvironmentID], id)
		if !full && f.last[id] == sig {
			continue
		}
		if err := f.rec.RecordAvailability(ctx, ct.EnvironmentID, lxcSubjectType, id, ct.Name, "", status, detail, at); err != nil {
			f.logger.Debug("lxc: availability report failed", "error", err, "container", ct.ID)
			delete(seen, id)
		}
	}
	if full {
		f.reconcile(ctx, present, at)
		f.synced = at
	}
	f.last = seen
}

// reconcile closes the spans of containers that are gone, per environment, and of every
// environment that no longer has a container.
func (f *availabilityFeed) reconcile(ctx context.Context, present map[string][]string, at time.Time) {
	live := map[string][]string{}
	for env, ids := range present {
		live[env] = []string{lxcScope}
		if err := f.rec.ReconcileAvailability(ctx, env, lxcSubjectType, lxcScope, ids, at); err != nil {
			f.logger.Debug("lxc: closing removed containers failed", "error", err, "env", env)
		}
	}
	if err := f.rec.ReconcileAvailabilityScopes(ctx, lxcSubjectType, live, at); err != nil {
		f.logger.Debug("lxc: closing containers of removed hosts failed", "error", err)
	}
}

func (p *LXCPlugin) startAvailabilityFeed() {
	rec, ok := availabilityRecorderOf(p.host.Lifecycle)
	if !ok || p.svc == nil {
		p.logger.Info("lxc: host has no availability recorder; container availability history inactive")
		return
	}
	containers := func(ctx context.Context) ([]Container, error) {
		ctx, cancel := context.WithTimeout(ctx, availabilityTimeout)
		defer cancel()
		return p.svc.List(ctx, "", false)
	}
	f := newAvailabilityFeed(rec, containers, p.logger)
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

func (p *LXCPlugin) stopAvailabilityFeed() {
	if p.availability == nil {
		return
	}
	p.availability.cancel()
	p.availability.wg.Wait()
	p.availability = nil
}
