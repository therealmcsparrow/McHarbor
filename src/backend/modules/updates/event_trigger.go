// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"sync"
	"time"

	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
)

// eventDebounce is how long a repeat of the same image event is ignored. A
// registry sends one webhook per tag and the pull events of a rollout arrive
// in a burst; one check covers them all.
const eventDebounce = 2 * time.Minute

// maxDebounceKeys caps the debounce map so a flood of distinct images cannot grow it.
const maxDebounceKeys = 4096

// EventResult says what an event did: Started counts the policy runs it queued.
type EventResult struct {
	Started  int
	Debounce bool
	Disabled bool
}

// EventTrigger turns an image event (a registry webhook or a Docker pull) into
// scoped runs of the enabled policies, so the schedule becomes the fallback.
type EventTrigger struct {
	runner *ContainerRunner
	ctx    func() context.Context
	window time.Duration

	mu   sync.Mutex
	seen map[string]time.Time
}

// NewEventTrigger builds a trigger over runner; ctx supplies the background
// context a queued run outlives the event in.
func NewEventTrigger(runner *ContainerRunner, ctx func() context.Context) *EventTrigger {
	return &EventTrigger{runner: runner, ctx: ctx, window: eventDebounce, seen: map[string]time.Time{}}
}

// debounced records key and reports whether it was already seen within the window.
func (t *EventTrigger) debounced(key string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.seen) >= maxDebounceKeys {
		for k, at := range t.seen { // bounded by maxDebounceKeys
			if now.Sub(at) >= t.window {
				delete(t.seen, k)
			}
		}
		if len(t.seen) >= maxDebounceKeys {
			return true
		}
	}
	if at, ok := t.seen[key]; ok && now.Sub(at) < t.window {
		return true
	}
	t.seen[key] = now
	return false
}

// Enqueue starts a scoped run of every enabled policy for scope, on the leader
// only, when the runner switch is on, and never in demo mode. source labels the
// history rows ("webhook" or "pull").
func (t *EventTrigger) Enqueue(ctx context.Context, source string, scope ImageScope) EventResult {
	var res EventResult
	if t == nil || t.runner == nil || coredemo.Active() || scope.Repo == "" {
		return res
	}
	r := t.runner
	enabled, err := runnerEnabled(ctx, r.db)
	if err != nil {
		r.logger.Warn("container updates: reading the runner switch for an event failed", "error", err)
		return res
	}
	if !enabled || (r.leader != nil && !r.leader(ctx)) {
		res.Disabled = true
		return res
	}
	if t.debounced(source+"|"+scope.key()+"|"+normalizeRepo(scope.Repo)+"|"+scope.Tag, r.now()) {
		res.Debounce = true
		return res
	}
	policies, err := r.svc.enabledPolicies(ctx)
	if err != nil {
		r.logger.Warn("container updates: listing policies for an event failed", "error", err)
		return res
	}
	for _, p := range policies { // bounded by enabledPolicies' LIMIT
		if !scope.allowsPolicy(p.ID) {
			continue
		}
		s := scope
		if r.StartScopedRun(t.ctx(), p, source, &s) { //nolint:contextcheck // the run outlives the event that started it
			res.Started++
		}
	}
	return res
}

// ImagePulled receives an image event from a Docker environment's event stream.
// Only a pull of a tagged reference counts; digest pulls and other actions are
// ignored. The run is scoped to the environment that pulled, so an agent
// environment is never swept because another one pulled.
func (r *ContainerRunner) ImagePulled(ctx context.Context, envID, ref, action string) {
	if action != "pull" || envID == "" {
		return
	}
	repo, tag, ok := updatableRef(ref)
	if !ok || r.trigger == nil {
		return
	}
	r.trigger.Enqueue(ctx, "pull", ImageScope{EnvID: envID, Repo: repo, Tag: tag})
}
