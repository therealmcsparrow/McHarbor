// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
)

// statusForEvent maps a Docker container action onto a span status. closes is true for
// destroy, which ends the span and opens none; ok is false for an action that says
// nothing about whether the container serves.
//
// health_status: starting is up, not degraded: the start period is a configured grace
// window, and counting it would make every deploy look like an incident. Its detail
// still says starting, and a passing check says healthy, so the strip shows the health.
func statusForEvent(action string) (status, detail string, closes, ok bool) {
	switch action {
	case "start", "restart", "unpause":
		return StatusUp, "running", false, true
	case "die", "stop", "kill":
		return StatusDown, "stopped", false, true
	case "pause":
		return StatusDown, "paused", false, true
	case "destroy":
		return "", "", true, true
	case "health_status: unhealthy":
		return StatusDegraded, "unhealthy", false, true
	case "health_status: healthy":
		return StatusUp, "healthy", false, true
	case "health_status: starting":
		return StatusUp, "starting", false, true
	case "health_status: running":
		return StatusUp, "running", false, true
	}
	return "", "", false, false
}

// statusForState maps a container list entry's state, and the health its status string
// carries, onto a span status.
func statusForState(state, status string) (string, string) {
	switch state {
	case "running":
		switch {
		case strings.Contains(status, "(unhealthy)"):
			return StatusDegraded, "unhealthy"
		case strings.Contains(status, "(healthy)"):
			return StatusUp, "healthy"
		case strings.Contains(status, "(health: starting)"):
			return StatusUp, "starting"
		}
		return StatusUp, "running"
	case "restarting":
		return StatusDown, "restarting"
	case "paused":
		return StatusDown, "paused"
	}
	return StatusDown, "stopped"
}

// containerObs is one container as the reconcile's list saw it.
type containerObs struct {
	ID, Name, Project, State, Status string
}

// isRecreateRename reports a container compose renamed to "<first 12 of its id>_<name>"
// while it recreates a service: the dying instance, not a subject of its own.
func isRecreateRename(name, id string) bool {
	return len(id) >= 12 && strings.HasPrefix(name, id[:12]+"_")
}

// startedFunc reads when Docker last started a container (State.StartedAt); ok is false
// when it cannot say.
type startedFunc func(ctx context.Context, containerID string) (time.Time, bool)

// seedConcurrency bounds the StartedAt inspects one environment's pass makes; over an
// agent each costs a round trip, and only subjects without a known open span need one.
const seedConcurrency = 8

// reconcileContainers records the listed state of every container in envID and closes
// the span of any container the list no longer has. It is idempotent, so it repairs
// events missed during a reconnect or while McHarbor was down without double counting.
// A running container with no known open span is up (plain running) from State.StartedAt
// when started can read it, so history begins when the container did, not at the first tick.
func reconcileContainers(ctx context.Context, store *Store, envID string, list []containerObs, at time.Time, started startedFunc) error {
	present := make(map[string]bool, len(list))
	seeds, err := seedStarts(ctx, store, envID, list, at, started)
	if err != nil {
		return err
	}
	for _, c := range list {
		if c.Name == "" || isRecreateRename(c.Name, c.ID) {
			continue
		}
		present[c.Name] = true
		status, detail := statusForState(c.State, c.Status)
		sub := Subject{EnvironmentID: envID, Type: SubjectContainer, ID: c.Name, Name: c.Name, GroupKey: c.Project, InstanceID: c.ID}
		// The back-dated stretch is plain running: the list says how healthy the
		// container is now, not how it was at StartedAt, so that health starts now.
		if t, ok := seeds[c.Name]; ok {
			if _, err := store.Record(ctx, sub, StatusUp, "running", t); err != nil {
				return err
			}
		}
		if _, err := store.Record(ctx, sub, status, detail, at); err != nil {
			return err
		}
	}
	_, err = store.CloseMissing(ctx, envID, SubjectContainer, present, at)
	return err
}

// seedStarts returns, per container name, the State.StartedAt its span should open at:
// only for a running container with no known open span, and only when the start lies
// after the subject's last known history and before at.
func seedStarts(ctx context.Context, store *Store, envID string, list []containerObs, at time.Time, started startedFunc) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if started == nil {
		return out, nil
	}
	type candidate struct {
		obs   containerObs
		floor time.Time
	}
	var cands []candidate
	for _, c := range list {
		if c.Name == "" || c.State != "running" || isRecreateRename(c.Name, c.ID) {
			continue
		}
		floor, ok, err := store.SeedFloor(ctx, envID, SubjectContainer, c.Name)
		if err != nil {
			return nil, err
		}
		if ok {
			cands = append(cands, candidate{obs: c, floor: floor})
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, seedConcurrency)
	for _, cand := range cands {
		wg.Add(1)
		sem <- struct{}{}
		// goroutine lifecycle: bounded by the WaitGroup below, so seedStarts returns only when every inspect is done.
		go func(cand candidate) {
			defer wg.Done()
			defer func() { <-sem }()
			t, ok := started(ctx, cand.obs.ID)
			if !ok || !t.Before(at) || !t.After(cand.floor) {
				return
			}
			mu.Lock()
			out[cand.obs.Name] = t
			mu.Unlock()
		}(cand)
	}
	wg.Wait()
	return out, nil
}

// containerEventHandler turns container.status_changed events into spans. A container is
// keyed by its name, so a compose recreate continues the same history.
func containerEventHandler(store *Store, logger *slog.Logger) func(context.Context, containersc.StatusChanged) {
	return func(ctx context.Context, ev containersc.StatusChanged) {
		if ev.EnvironmentID == "" || ev.Name == "" || isRecreateRename(ev.Name, ev.ContainerID) {
			return
		}
		status, detail, closes, ok := statusForEvent(ev.Action)
		if !ok {
			return
		}
		at := ev.At
		if at.IsZero() {
			at = time.Now()
		}
		var err error
		if closes {
			_, err = store.Close(ctx, ev.EnvironmentID, SubjectContainer, ev.Name, ev.ContainerID, at)
		} else {
			sub := Subject{EnvironmentID: ev.EnvironmentID, Type: SubjectContainer, ID: ev.Name, Name: ev.Name, GroupKey: ev.Project, InstanceID: ev.ContainerID}
			_, err = store.Record(ctx, sub, status, detail, at)
		}
		if err != nil && logger != nil {
			logger.Warn("availability: recording a container event failed", "env", ev.EnvironmentID, "container", ev.Name, "action", ev.Action, "error", err)
		}
	}
}
