// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// Verified states the monitor records on a TPM environment's storage row.
const (
	sealedStateOK          = "ok"
	sealedStateUnavailable = "unavailable"
)

// sealedMonitorInterval is how often each TPM environment's sealed root is checked.
const sealedMonitorInterval = 5 * time.Minute

// sealedHelperMaxAge is how old a sealed helper must be before the sweep treats it as a leftover; it
// is well above the 30 s a view or a seed takes, so a live helper is never touched.
const sealedHelperMaxAge = 10 * time.Minute

// sealedSeederLabelValue is the SecretVolumeLabel value core/docker puts on its never-started seeder
// and root helpers; the volumes themselves carry "true" and are never swept.
const sealedSeederLabelValue = "seeder"

// sealedIdleVolumeAge is how long a secret volume no container mounts is kept: past a deploy's seed,
// image pull and compose start. Every deploy recreates its volume, so an older idle one is never reused.
const sealedIdleVolumeAge = time.Hour

// sealedMonitor watches the sealed root of every TPM environment and publishes one event when it
// goes away and one when it returns. The probe and the sweep are fields so tests can answer them.
type sealedMonitor struct {
	store *sealedStore
	// probe returns nil when the root's marker is visible, an error wrapping docker.ErrSealedRootMissing
	// when it is not, and any other error when the daemon could not say.
	probe func(ctx context.Context, envID, root string) error
	// sweep removes leftover sealed helpers from envID's daemon.
	sweep func(ctx context.Context, envID string)
	// volumes removes envID's idle secret volumes, then names the secret volumes it still has.
	volumes func(ctx context.Context, envID string) ([]string, error)
	// dirSweep deletes the directories under a mounted TPM root that no name in keep binds any more.
	dirSweep func(ctx context.Context, envID, root string, keep []string)
	bus      *hooks.Bus
	log      *slog.Logger
	// demo reports demo mode, in which nothing outside the fake transport is touched; nil means off.
	demo func() bool
	now  func() time.Time
}

func (m *sealedMonitor) logger() *slog.Logger {
	if m.log != nil {
		return m.log
	}
	return slog.Default()
}

func (m *sealedMonitor) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// Tick checks every TPM environment once. An environment whose daemon could not answer keeps its
// last recorded state, because an unreachable daemon says nothing about the root.
func (m *sealedMonitor) Tick(ctx context.Context) {
	if m.demo != nil && m.demo() {
		return
	}
	envs, err := m.store.TPMEnvironments(ctx)
	if err != nil {
		m.logger().Error("sealed storage monitor: listing environments failed", "error", err)
		return
	}
	var mounted []TPMEnvironment
	for _, env := range envs {
		if ctx.Err() != nil {
			return
		}
		if m.check(ctx, env) {
			mounted = append(mounted, env)
		}
		if m.sweep != nil {
			m.sweep(ctx, env.EnvID)
		}
	}
	m.sweepDirs(ctx, envs, mounted)
}

// sweepDirs sweeps the directories of each mounted TPM root, keeping the secret volumes of every TPM
// environment: two environments may share a root, so one daemon's list alone would delete the
// other's live files. Any environment that cannot list its volumes stops the sweep for this tick.
func (m *sealedMonitor) sweepDirs(ctx context.Context, envs, mounted []TPMEnvironment) {
	if m.volumes == nil || m.dirSweep == nil || len(mounted) == 0 {
		return
	}
	var keep []string
	for _, env := range envs {
		names, err := m.volumes(ctx, env.EnvID)
		if err != nil {
			m.logger().Warn("sealed dir sweep skipped: listing secret volumes failed", "env", env.EnvID, "error", err)
			return
		}
		keep = append(keep, names...)
	}
	for _, env := range mounted {
		if ctx.Err() != nil {
			return
		}
		m.dirSweep(ctx, env.EnvID, env.Root, keep)
	}
}

// check probes one environment and, on a change of state, records it and publishes the event; the
// state is recorded only after a successful publish so a full queue is retried on the next tick. It
// reports whether the root's marker was seen, the one state in which its directories may be swept.
func (m *sealedMonitor) check(ctx context.Context, env TPMEnvironment) bool {
	err := m.probe(ctx, env.EnvID, env.Root)
	var next string
	switch {
	case err == nil:
		next = sealedStateOK
	case errors.Is(err, docker.ErrSealedRootMissing):
		next = sealedStateUnavailable
	default:
		m.logger().Warn("sealed storage monitor: root check inconclusive", "env", env.EnvID, "error", err)
		return false
	}
	if next == env.VerifiedState {
		return next == sealedStateOK
	}
	status := sealedsecrets.StorageStatus{EnvironmentID: env.EnvID, Root: env.Root}
	switch {
	case next == sealedStateUnavailable:
		status.Reason = "the sealed root's marker is not visible"
		if !hooks.Publish(m.bus, sealedsecrets.UnavailableEvent, status) {
			m.logger().Warn("sealed storage monitor: event queue full, will retry", "env", env.EnvID)
			return next == sealedStateOK
		}
		m.logger().Error("sealed secret storage is not available", "env", env.EnvID, "root", env.Root, "error", err)
	case env.VerifiedState == sealedStateUnavailable:
		if !hooks.Publish(m.bus, sealedsecrets.ResolvedEvent, status) {
			m.logger().Warn("sealed storage monitor: event queue full, will retry", "env", env.EnvID)
			return next == sealedStateOK
		}
		m.logger().Info("sealed secret storage is available again", "env", env.EnvID)
	}
	if err := m.store.SetVerified(ctx, env.EnvID, next, m.clock()); err != nil {
		m.logger().Error("sealed storage monitor: recording the state failed", "env", env.EnvID, "error", err)
	}
	return next == sealedStateOK
}

// sweepAll removes leftover sealed helpers from every environment once, so a crash that left one
// behind in a plain environment is cleaned at start as well.
func (m *sealedMonitor) sweepAll(ctx context.Context) {
	if m.sweep == nil || (m.demo != nil && m.demo()) {
		return
	}
	ids, err := m.store.EnvironmentIDs(ctx)
	if err != nil {
		m.logger().Warn("sealed helper sweep: listing environments failed", "error", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		m.sweep(ctx, id)
	}
}

// Run sweeps every environment once, then checks the TPM ones now and every sealedMonitorInterval
// until ctx ends.
func (m *sealedMonitor) Run(ctx context.Context) {
	m.sweepAll(ctx)
	m.Tick(ctx)
	ticker := time.NewTicker(sealedMonitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.Tick(ctx)
		}
	}
}

// sweepSealedHelpers removes the seeder, root and view helpers McHarbor left behind: only containers
// carrying one of those two McHarbor labels and older than sealedHelperMaxAge, each by its id.
func sweepSealedHelpers(ctx context.Context, d helperctr.Docker, now time.Time) int {
	removed := 0
	removed += removeOldByLabel(ctx, d, docker.SecretVolumeLabel, sealedSeederLabelValue, now)
	n, err := helperctr.Sweep(ctx, d, sealedViewPurpose, sealedHelperMaxAge, now)
	if err != nil {
		slog.Warn("sealed helper sweep failed", "error", err)
	}
	return removed + n
}

// removeOldByLabel force-removes every container whose label key holds value and is older than
// sealedHelperMaxAge, and returns how many it removed.
func removeOldByLabel(ctx context.Context, d helperctr.Docker, key, value string, now time.Time) int {
	listCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	res, err := d.ContainerList(listCtx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", key+"="+value),
	})
	cancel()
	if err != nil {
		slog.Warn("listing sealed helpers failed", "label", key, "error", err)
		return 0
	}
	removed := 0
	for _, c := range res.Items {
		if c.Labels[key] != value || now.Sub(time.Unix(c.Created, 0)) < sealedHelperMaxAge {
			continue
		}
		rmCtx, rmCancel := context.WithTimeout(ctx, helperctr.CallTimeout)
		_, err := d.ContainerRemove(rmCtx, c.ID, client.ContainerRemoveOptions{Force: true})
		rmCancel()
		if err != nil {
			slog.Warn("removing a leftover sealed helper failed", "container", c.ID, "error", err)
			continue
		}
		removed++
	}
	return removed
}

// newDockerSealedMonitor wires the monitor to the app's Docker pool: the probe looks for the marker
// through a helper of the environment's own daemon, the sweep removes that daemon's leftovers.
func newDockerSealedMonitor(store *sealedStore, pool *docker.ClientPool, bus *hooks.Bus, log *slog.Logger, demo func() bool) *sealedMonitor {
	return &sealedMonitor{
		store: store,
		bus:   bus,
		log:   log,
		demo:  demo,
		probe: dockerMarkerProbe(pool),
		sweep: func(ctx context.Context, envID string) {
			if pool == nil {
				return
			}
			cli, err := pool.GetContext(ctx, envID)
			if err != nil {
				return
			}
			sweepSealedHelpers(ctx, cli, time.Now())
		},
		volumes: func(ctx context.Context, envID string) ([]string, error) {
			if pool == nil {
				return nil, errors.New("no docker pool")
			}
			cli, err := pool.GetContext(ctx, envID)
			if err != nil {
				return nil, fmt.Errorf("getting the docker client of %s: %w", envID, err)
			}
			if n, err := docker.RemoveIdleSecretVolumes(ctx, cli, sealedIdleVolumeAge, time.Now()); err != nil {
				slog.Warn("removing idle secret volumes failed", "env", envID, "error", err)
			} else if n > 0 {
				slog.Info("removed idle secret volumes", "env", envID, "count", n)
			}
			vols, err := docker.ListSecretVolumes(ctx, cli)
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(vols))
			for _, v := range vols {
				names = append(names, v.Name)
			}
			return names, nil
		},
		dirSweep: func(ctx context.Context, envID, root string, keep []string) {
			if pool == nil {
				return
			}
			cli, err := pool.GetContext(ctx, envID)
			if err != nil {
				return
			}
			img, err := helperctr.Resolve(ctx, cli)
			if err != nil {
				slog.Warn("sealed dir sweep: helper image unavailable", "env", envID, "error", err)
				return
			}
			if err := docker.SweepSealedDirs(ctx, cli, img, root, keep); err != nil {
				slog.Warn("sealed dir sweep failed", "env", envID, "root", root, "error", err)
			}
		},
	}
}

// dockerMarkerProbe looks for root's marker through a helper on envID's own daemon, the check a
// deploy runs; the monitor and the verification share it.
func dockerMarkerProbe(pool *docker.ClientPool) func(ctx context.Context, envID, root string) error {
	return func(ctx context.Context, envID, root string) error {
		if pool == nil {
			return errors.New("no docker pool")
		}
		cli, err := pool.GetContext(ctx, envID)
		if err != nil {
			return fmt.Errorf("getting the docker client of %s: %w", envID, err)
		}
		img, err := helperctr.Resolve(ctx, cli)
		if err != nil {
			return fmt.Errorf("resolving the helper image: %w", err)
		}
		return docker.CheckSealedRoot(ctx, cli, img, root)
	}
}
