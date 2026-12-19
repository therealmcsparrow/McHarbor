// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Pod availability history.
//
// The host keeps the spans; this plugin only says what each pod is doing. It reaches the
// host's recorder by asserting availabilityRecorder on its Lifecycle handle, an interface
// declared here with builtin types only, so no shared package is linked.
// podAvailabilityType must match the availability-source capability in plugin.yaml.
//
// A pod's subject id is "<environment id>/<pod id>" and each environment reconciles only
// its own "<environment id>/" scope.

const (
	podAvailabilityType    = "podman_pod"
	availabilityInterval   = time.Minute
	availabilityEnvTimeout = 30 * time.Second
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

// envScope is the subject-id prefix of one environment's pods.
func envScope(envID string) string { return envID + "/" }

// podAvailability maps libpod's pod state onto the host's statuses, with the pod's own
// word for it as the detail: a running pod is up, one with some containers down or paused
// is degraded, and any other settled state is down.
func podAvailability(p Pod) (status, detail string) {
	detail = p.Status
	switch strings.ToLower(p.Status) {
	case "running":
		return "up", detail
	case "degraded", "paused":
		return "degraded", detail
	case "created", "stopped", "exited", "dead", "error":
		return "down", detail
	}
	return "unknown", detail
}

// podLister reads one environment's pods; it returns ErrNotPodman for an environment that
// does not serve libpod.
type podLister func(ctx context.Context, envID string) ([]Pod, error)

// reportEnvironment records every pod of one environment, then closes the spans of that
// environment's pods it no longer has.
func reportEnvironment(ctx context.Context, rec availabilityRecorder, list podLister, envID string, at time.Time) error {
	pods, err := list(ctx, envID)
	if err != nil {
		return err
	}
	scope := envScope(envID)
	present := make([]string, 0, len(pods))
	for _, p := range pods {
		if p.ID == "" {
			continue
		}
		status, detail := podAvailability(p)
		id := scope + p.ID
		if err := rec.RecordAvailability(ctx, envID, podAvailabilityType, id, p.Name, "", status, detail, at); err != nil {
			return err
		}
		present = append(present, id)
	}
	return rec.ReconcileAvailability(ctx, envID, podAvailabilityType, scope, present, at)
}

// reportEnvironments runs one pass: a Podman environment reports its pods, one that cannot
// be read is marked unknown so it never keeps counting as up, and one that does not serve
// libpod drops out of the live set so the host closes any pods it once reported.
func reportEnvironments(ctx context.Context, rec availabilityRecorder, list podLister, envIDs []string, logger func(msg string, args ...any)) {
	live := map[string][]string{}
	defer func() {
		if err := rec.ReconcileAvailabilityScopes(ctx, podAvailabilityType, live, time.Now()); err != nil {
			logger("podman: closing the pods of departed environments failed", "error", err)
		}
	}()
	for _, envID := range envIDs {
		envCtx, cancel := context.WithTimeout(ctx, availabilityEnvTimeout)
		err := reportEnvironment(envCtx, rec, list, envID, time.Now())
		cancel()
		switch {
		case err == nil:
			live[envID] = []string{envScope(envID)}
		case errors.Is(err, ErrNotPodman), errors.Is(err, ErrAgentNoSocket), errors.Is(err, ErrAgentTransport),
			errors.Is(err, ErrTransportUnsupported), errors.Is(err, ErrAgentOutdated):
			// Not a Podman engine this plugin can read: nothing to report, and the live set omits it.
		case errors.Is(err, ErrAgentOffline):
			// An offline agent is quiet, not an error worth a log line a minute.
			live[envID] = []string{envScope(envID)}
			if merr := rec.MarkAvailabilityUnknown(ctx, envID, podAvailabilityType, envScope(envID), "environment_unreachable", time.Now()); merr != nil {
				logger("podman: marking an offline agent's pods unknown failed", "error", merr, "env", envID)
			}
		default:
			logger("podman: pod availability report failed; marking the environment's pods unknown", "error", err, "env", envID)
			live[envID] = []string{envScope(envID)}
			if merr := rec.MarkAvailabilityUnknown(ctx, envID, podAvailabilityType, envScope(envID), "environment_unreachable", time.Now()); merr != nil {
				logger("podman: marking an unreachable environment's pods unknown failed", "error", merr, "env", envID)
			}
		}
	}
}

// availabilityFeed polls every Docker environment once a minute, on the node the host
// records on.
type availabilityFeed struct {
	plugin *PodmanPlugin
	rec    availabilityRecorder
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (p *PodmanPlugin) startAvailabilityFeed() {
	rec, ok := availabilityRecorderOf(p.host.Lifecycle)
	if !ok {
		if p.host.Logger != nil {
			p.host.Logger.Info("podman: host has no availability recorder; pod availability history inactive")
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &availabilityFeed{plugin: p, rec: rec, cancel: cancel}
	p.availability = f
	f.wg.Add(1)
	go f.run(ctx)
}

func (p *PodmanPlugin) stopAvailabilityFeed() {
	if p.availability == nil {
		return
	}
	p.availability.cancel()
	p.availability.wg.Wait()
	p.availability = nil
}

func (f *availabilityFeed) run(ctx context.Context) {
	defer f.wg.Done()
	for {
		f.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(availabilityInterval):
		}
	}
}

func (f *availabilityFeed) tick(ctx context.Context) {
	p := f.plugin
	if p.svc == nil || p.host.Workflows == nil || !f.rec.AvailabilityActive() {
		return
	}
	idCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	envIDs, err := p.host.Workflows.DockerEnvironmentIDs(idCtx)
	cancel()
	logger := func(msg string, args ...any) {
		if p.host.Logger != nil {
			p.host.Logger.Debug(msg, args...)
		}
	}
	if err != nil {
		logger("podman: availability feed cannot list environments", "error", err)
		return
	}
	f.report(ctx, p.svc.Pods, envIDs, logger)
}

// report runs one pass only on the node the host records on, the cluster's reconcile
// leader, so a follower does not read the engines at all.
func (f *availabilityFeed) report(ctx context.Context, list podLister, envIDs []string, logger func(msg string, args ...any)) {
	if !f.rec.AvailabilityActive() {
		return
	}
	reportEnvironments(ctx, f.rec, list, envIDs, logger)
}
