// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/moby/moby/api/types/swarm"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Service availability history.
//
// The host keeps the spans; this plugin only says what each service is doing. It reaches
// the host's recorder by asserting availabilityRecorder on its Lifecycle handle, an
// interface declared here with builtin types only, so no shared package is linked.
// serviceAvailabilityType must match the availability-source capability in plugin.yaml.
//
// A service's subject id is "<environment id>/<service id>" and each environment
// reconciles only its own "<environment id>/" scope.

const (
	serviceAvailabilityType = "swarm_service"
	availabilityInterval    = time.Minute
	availabilityEnvTimeout  = 30 * time.Second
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

// envScope is the subject-id prefix of one environment's services.
func envScope(envID string) string { return envID + "/" }

// serviceAvailability maps a service's running count against its desired count onto the
// host's statuses. skip is true for job services, whose tasks are meant to finish, so a
// completed job is never a serving subject and the reconcile closes its span.
func serviceAvailability(s swarm.Service) (status, detail string, skip bool) {
	if s.Spec.Mode.ReplicatedJob != nil || s.Spec.Mode.GlobalJob != nil {
		return "", "", true
	}
	st := s.ServiceStatus
	if st == nil {
		return "unknown", "no task counts", false
	}
	// The detail is fixed per status, never the live count, so a replica count that moves
	// within one status does not open a new span.
	switch {
	case st.DesiredTasks == 0:
		return "down", "scaled to 0", false
	case st.RunningTasks == 0:
		return "down", "no replicas running", false
	case st.RunningTasks < st.DesiredTasks:
		return "degraded", "fewer replicas running than desired", false
	}
	return "up", "all replicas running", false
}

// serviceLister reads one environment's services; it returns ErrSwarmNotInitialised or
// ErrNotManager for an environment that is not a Swarm manager.
type serviceLister func(ctx context.Context, envID string) ([]swarm.Service, error)

// reportEnvironment records every serving service of one environment, then closes the
// spans of that environment's services it no longer has.
func reportEnvironment(ctx context.Context, rec availabilityRecorder, list serviceLister, envID string, at time.Time) error {
	services, err := list(ctx, envID)
	if err != nil {
		return err
	}
	scope := envScope(envID)
	present := make([]string, 0, len(services))
	for _, s := range services {
		status, detail, skip := serviceAvailability(s)
		if skip || s.ID == "" {
			continue
		}
		id := scope + s.ID
		if err := rec.RecordAvailability(ctx, envID, serviceAvailabilityType, id, s.Spec.Name, s.Spec.Labels[StackNamespaceLabel], status, detail, at); err != nil {
			return err
		}
		present = append(present, id)
	}
	return rec.ReconcileAvailability(ctx, envID, serviceAvailabilityType, scope, present, at)
}

// reportEnvironments runs one pass: a Swarm manager reports its services, one that cannot
// be read is marked unknown so it never keeps counting as up, and one that is no longer a
// Swarm manager drops out of the live set so the host closes its services.
func reportEnvironments(ctx context.Context, rec availabilityRecorder, list serviceLister, envIDs []string, logger func(msg string, args ...any)) {
	live := map[string][]string{}
	defer func() {
		if err := rec.ReconcileAvailabilityScopes(ctx, serviceAvailabilityType, live, time.Now()); err != nil {
			logger("swarm: closing the services of departed environments failed", "error", err)
		}
	}()
	for _, envID := range envIDs {
		envCtx, cancel := context.WithTimeout(ctx, availabilityEnvTimeout)
		err := reportEnvironment(envCtx, rec, list, envID, time.Now())
		cancel()
		switch {
		case err == nil:
			live[envID] = []string{envScope(envID)}
		case errors.Is(err, ErrSwarmNotInitialised) || errors.Is(err, ErrNotManager):
			// Not a manager (any more): nothing to report, and the live set omits it.
		default:
			logger("swarm: service availability report failed; marking the environment's services unknown", "error", err, "env", envID)
			live[envID] = []string{envScope(envID)}
			if merr := rec.MarkAvailabilityUnknown(ctx, envID, serviceAvailabilityType, envScope(envID), "environment_unreachable", time.Now()); merr != nil {
				logger("swarm: marking an unreachable environment's services unknown failed", "error", merr, "env", envID)
			}
		}
	}
}

// availabilityFeed polls every Docker environment once a minute, on the node the host
// records on.
type availabilityFeed struct {
	plugin *SwarmPlugin
	rec    availabilityRecorder
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (p *SwarmPlugin) startAvailabilityFeed() {
	rec, ok := availabilityRecorderOf(p.host.Lifecycle)
	if !ok {
		if p.host.Logger != nil {
			p.host.Logger.Info("swarm: host has no availability recorder; service availability history inactive")
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &availabilityFeed{plugin: p, rec: rec, cancel: cancel}
	p.availability = f
	f.wg.Add(1)
	go f.run(ctx)
}

func (p *SwarmPlugin) stopAvailabilityFeed() {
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
	svc := p.incidentService()
	if svc == nil || p.host.Workflows == nil || !f.rec.AvailabilityActive() {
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
		logger("swarm: availability feed cannot list environments", "error", err)
		return
	}
	list := func(ctx context.Context, envID string) ([]swarm.Service, error) {
		cli, err := svc.requireManager(ctx, envID)
		if err != nil {
			return nil, err
		}
		res, err := cli.ServiceList(ctx, client.ServiceListOptions{Status: true})
		if err != nil {
			return nil, fmt.Errorf("service list: %w", err)
		}
		return res.Items, nil
	}
	f.report(ctx, list, envIDs, logger)
}

// report runs one pass only on the node the host records on, the cluster's reconcile
// leader, so a follower does not read the daemons at all.
func (f *availabilityFeed) report(ctx context.Context, list serviceLister, envIDs []string, logger func(msg string, args ...any)) {
	if !f.rec.AvailabilityActive() {
		return
	}
	reportEnvironments(ctx, f.rec, list, envIDs, logger)
}
