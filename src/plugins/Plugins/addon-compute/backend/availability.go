// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Storage pool and guest network availability history.
//
// This plugin runs no guests (addon-kvm and addon-lxc report those); what it owns and can be
// up or down is each host's storage pools and guest networks. The host keeps the spans and
// this plugin only says what each one is doing. It reaches the host's recorder by asserting
// availabilityRecorder on its Lifecycle handle, an interface declared here with builtin types
// only, so no shared package and no built .so changes. The subject types must match the
// availability-source capabilities in plugin.yaml.
//
// A pool is sampled through the agent once a pass; networks report the state already stored.

const (
	poolSubjectType    = "compute_pool"
	networkSubjectType = "compute_network"
	// poolScope and networkScope are the subject-id prefixes; the host requires a scope to
	// end in a slash and closes only the spans under it.
	poolScope            = "pool/"
	networkScope         = "network/"
	availabilityInterval = time.Minute
	availabilityTimeout  = 90 * time.Second
	// poolSampleConcurrency bounds the pools sampled at once, so a few slow pools cannot use up
	// the pass for the rest.
	poolSampleConcurrency = 4
	// availabilityRefresh re-sends every subject even when nothing changed, so a host that
	// restarted or changed leader converges without waiting for the next transition.
	availabilityRefresh = 10 * time.Minute
)

// poolSampleTimeout is how long one pool sample may take; a variable so a test can shorten it.
var poolSampleTimeout = 10 * time.Second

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

// objectAvailability maps a pool's or network's stored state onto the host's four statuses,
// with the state itself as the detail.
func objectAvailability(state string) (status, detail string) {
	switch state {
	case StateReady:
		return "up", state
	case StateError:
		return "down", state
	}
	return "unknown", StateUnknown
}

// availabilitySubject is one pool or network as the feed sees it.
type availabilitySubject struct {
	Type          string
	Scope         string
	ID            string
	EnvironmentID string
	Name          string
	State         string
}

// availabilitySubjects lists every pool and network the feed reports on.
type availabilitySubjects func(ctx context.Context) ([]availabilitySubject, error)

// availabilityFeed reports pool and network state to the host once per change.
type availabilityFeed struct {
	rec      availabilityRecorder
	subjects availabilitySubjects
	logger   pluginLogger
	now      func() time.Time

	mu     sync.Mutex
	last   map[string]string
	synced time.Time

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newAvailabilityFeed(rec availabilityRecorder, subjects availabilitySubjects, logger pluginLogger) *availabilityFeed {
	return &availabilityFeed{rec: rec, subjects: subjects, logger: logger, now: time.Now, last: map[string]string{}}
}

// tick runs one pass. A node that is not the recording leader forgets what it sent, so it
// reports everything again if it becomes the leader later. Only changed subjects are sent,
// except on the refresh pass, which also closes the spans of subjects that vanished.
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
	list, err := f.subjects(ctx)
	if err != nil {
		f.logger.Debug("compute: availability feed cannot list pools and networks", "error", err)
		return
	}
	at := f.now()
	full := f.synced.IsZero() || at.Sub(f.synced) >= availabilityRefresh
	seen := map[string]string{}
	// present is keyed by subject type, then environment.
	present := map[string]map[string][]string{poolSubjectType: {}, networkSubjectType: {}}
	for i := range list {
		s := &list[i]
		if s.EnvironmentID == "" {
			continue
		}
		status, detail := objectAvailability(s.State)
		id := s.Scope + s.ID
		key := s.Type + "|" + id
		sig := s.EnvironmentID + "|" + s.Name + "|" + status + "|" + detail
		seen[key] = sig
		present[s.Type][s.EnvironmentID] = append(present[s.Type][s.EnvironmentID], id)
		if !full && f.last[key] == sig {
			continue
		}
		if err := f.rec.RecordAvailability(ctx, s.EnvironmentID, s.Type, id, s.Name, "", status, detail, at); err != nil {
			f.logger.Debug("compute: availability report failed", "error", err, "type", s.Type, "id", s.ID)
			delete(seen, key)
		}
	}
	if full {
		f.reconcile(ctx, poolSubjectType, poolScope, present[poolSubjectType], at)
		f.reconcile(ctx, networkSubjectType, networkScope, present[networkSubjectType], at)
		f.synced = at
	}
	f.last = seen
}

// reconcile closes the spans of subjects of one type that are gone, per environment, and of
// every environment that no longer has one.
func (f *availabilityFeed) reconcile(ctx context.Context, subjectType, scope string, present map[string][]string, at time.Time) {
	live := map[string][]string{}
	for env, ids := range present {
		live[env] = []string{scope}
		if err := f.rec.ReconcileAvailability(ctx, env, subjectType, scope, ids, at); err != nil {
			f.logger.Debug("compute: closing removed subjects failed", "error", err, "type", subjectType, "env", env)
		}
	}
	if err := f.rec.ReconcileAvailabilityScopes(ctx, subjectType, live, at); err != nil {
		f.logger.Debug("compute: closing subjects of removed hosts failed", "error", err, "type", subjectType)
	}
}

// listAvailabilitySubjects reads every pool and network. Nothing else samples a pool on a
// schedule (its state only moved when someone pressed refresh), so each pass samples them
// here, a few at a time and each under its own timeout. A pool that cannot be sampled (agent
// offline, timeout, pass out of time) reports unknown and its stored row is left untouched; one
// the reachable agent fails reports down.
// Networks have no probe and report stored state.
func (s *Service) listAvailabilitySubjects(ctx context.Context) ([]availabilitySubject, error) {
	pools, err := s.ListPools(ctx, "")
	if err != nil {
		return nil, err
	}
	sem := make(chan struct{}, poolSampleConcurrency)
	var wg sync.WaitGroup
	for i := range pools {
		// A pool the pass never got to stays unknown, like one that could not be reached.
		pools[i].State = StateUnknown
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			sampleCtx, cancel := context.WithTimeout(ctx, poolSampleTimeout)
			defer cancel()
			fresh, outcome, rerr := s.samplePoolIfReachable(sampleCtx, pools[i].ID)
			switch {
			case rerr != nil || outcome == poolNotReached:
				// Not reached is not broken: unknown, and the stored row is left alone.
			case outcome == poolBroken:
				pools[i].State = StateError
			default:
				pools[i] = fresh
			}
		}()
	}
	wg.Wait()
	networks, err := s.ListNetworks(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]availabilitySubject, 0, len(pools)+len(networks))
	for _, p := range pools {
		out = append(out, availabilitySubject{Type: poolSubjectType, Scope: poolScope, ID: p.ID, EnvironmentID: p.EnvironmentID, Name: p.Name, State: p.State})
	}
	for _, n := range networks {
		out = append(out, availabilitySubject{Type: networkSubjectType, Scope: networkScope, ID: n.ID, EnvironmentID: n.EnvironmentID, Name: n.Name, State: n.State})
	}
	return out, nil
}

func (p *ComputePlugin) startAvailabilityFeed() {
	rec, ok := availabilityRecorderOf(p.host.Lifecycle)
	if !ok || p.svc == nil {
		p.logger.Info("compute: host has no availability recorder; pool and network availability history inactive")
		return
	}
	subjects := func(ctx context.Context) ([]availabilitySubject, error) {
		ctx, cancel := context.WithTimeout(ctx, availabilityTimeout)
		defer cancel()
		return p.svc.listAvailabilitySubjects(ctx)
	}
	f := newAvailabilityFeed(rec, subjects, p.logger)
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

func (p *ComputePlugin) stopAvailabilityFeed() {
	if p.availability == nil {
		return
	}
	p.availability.cancel()
	p.availability.wg.Wait()
	p.availability = nil
}
