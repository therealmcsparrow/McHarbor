// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"log/slog"
	"strings"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
)

// statusForEvent maps a Docker container action onto a span status. closes is true for
// destroy, which ends the span and opens none; ok is false for an action that says
// nothing about whether the container serves.
//
// health_status: starting is up, not degraded: the start period is a configured grace
// window, and counting it would make every deploy look like an incident.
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
	case "health_status: healthy", "health_status: starting", "health_status: running":
		return StatusUp, "running", false, true
	}
	return "", "", false, false
}

// statusForState maps a container list entry's state, and the health its status string
// carries, onto a span status.
func statusForState(state, status string) (string, string) {
	switch state {
	case "running":
		if strings.Contains(status, "(unhealthy)") {
			return StatusDegraded, "unhealthy"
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

// reconcileContainers records the listed state of every container in envID and closes
// the span of any container the list no longer has. It is idempotent, so it repairs
// events missed during a reconnect or while McHarbor was down without double counting.
func reconcileContainers(ctx context.Context, store *Store, envID string, list []containerObs, at time.Time) error {
	present := make(map[string]bool, len(list))
	for _, c := range list {
		if c.Name == "" {
			continue
		}
		present[c.Name] = true
		status, detail := statusForState(c.State, c.Status)
		sub := Subject{EnvironmentID: envID, Type: SubjectContainer, ID: c.Name, Name: c.Name, GroupKey: c.Project, InstanceID: c.ID}
		if _, err := store.Record(ctx, sub, status, detail, at); err != nil {
			return err
		}
	}
	_, err := store.CloseMissing(ctx, envID, SubjectContainer, present, at)
	return err
}

// containerEventHandler turns container.status_changed events into spans. A container is
// keyed by its name, so a compose recreate continues the same history.
func containerEventHandler(store *Store, logger *slog.Logger) func(context.Context, containersc.StatusChanged) {
	return func(ctx context.Context, ev containersc.StatusChanged) {
		if ev.EnvironmentID == "" || ev.Name == "" {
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
