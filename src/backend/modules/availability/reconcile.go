// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	coreSettings "github.com/therealmcsparrow/mcharbor/core/settings"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// TickInterval is how often the reconcile runs; the gap check at start-up allows two.
const TickInterval = time.Minute

// StaleAfter is how long a plugin-fed open span may go unconfirmed by a complete list
// before it is marked unknown; ten polls of a one-minute source.
const StaleAfter = 10 * time.Minute

// pruneEvery spaces retention runs; one an hour is plenty for a day-granular setting.
const pruneEvery = time.Hour

// pruneBatch is how many spans one retention DELETE removes.
const pruneBatch = 5000

// envConcurrency bounds how many environments a tick lists at once; an agent list costs
// seconds, so a sequential sweep of a large fleet would overrun the tick.
const envConcurrency = 8

// degradedLatency and staleFactor match the agent health strip's thresholds, so an
// environment reads degraded here exactly when its agent card does.
const (
	degradedLatency = 2 * time.Second
	staleFactor     = 2
)

// envObs is what one tick learned about an environment's connection. Remote is an agent
// held by another node of the cluster: connected, but with no keepalive this node can read.
type envObs struct {
	Agent         bool
	EverConnected bool
	Connected     bool
	Remote        bool
	Keepalive     coreagent.Keepalive
	ListErr       error
}

// environmentStatus derives an environment's status from its connection state; the
// detail is a token the UI translates.
func environmentStatus(o envObs, ping time.Duration, now time.Time) (string, string) {
	if !o.Agent {
		if o.ListErr != nil {
			return StatusDown, "unreachable"
		}
		return StatusUp, "online"
	}
	if !o.Connected {
		if !o.EverConnected {
			return StatusUnknown, "never_connected"
		}
		return StatusDown, "offline"
	}
	if o.Remote {
		if o.ListErr != nil {
			return StatusDegraded, "docker_unreachable"
		}
		return StatusUp, "online"
	}
	stale := time.Duration(staleFactor) * ping
	ka := o.Keepalive
	if !ka.LastPong.IsZero() && now.Sub(ka.LastPong) > stale {
		return StatusDegraded, "agent_stale"
	}
	if ka.LastPong.IsZero() && !ka.LastPing.IsZero() && now.Sub(ka.LastPing) > stale {
		return StatusDegraded, "agent_stale"
	}
	if ka.Latency > degradedLatency {
		return StatusDegraded, "agent_slow"
	}
	if o.ListErr != nil {
		return StatusDegraded, "docker_unreachable"
	}
	return StatusUp, "online"
}

// Reconciler is the leader-only tick: it records every environment's connection state
// and every container's listed state, closes what vanished, and prunes past retention.
type Reconciler struct {
	db     *sql.DB
	store  *Store
	logger *slog.Logger
	// localAgent reads the keepalive of an agent connected to this node.
	localAgent func(ctx context.Context, envID string) (coreagent.Keepalive, bool)
	// owner reads the cluster-wide lease on an agent connection; nil on a single node.
	owner  AgentOwner
	nodeID string
	// caps says which plugin subject types still have a loaded source.
	caps *plugincaps.Registry
	// list lists an environment's containers, forwarded to the node holding its agent.
	list func(ctx context.Context, envID string) ([]containerObs, error)
	// started reads a container's State.StartedAt, to open a first span when it began.
	started func(ctx context.Context, envID, containerID string) (time.Time, bool)

	lastPrune time.Time
	mu        sync.Mutex
}

// AgentOwner names the node of the cluster that holds an agent environment's connection,
// from the cluster-wide lease; held is false when no live node holds it.
type AgentOwner func(ctx context.Context, envID string) (nodeID string, held bool, err error)

// NewReconciler returns the tick over the service's store and the Docker pool. owner and
// nodeID come from the node link on a cluster, so an agent held by another node is never
// judged offline here; on a single node owner is nil.
func NewReconciler(svc *Service, pool *docker.ClientPool, caps *plugincaps.Registry, owner AgentOwner, nodeID string, logger *slog.Logger) *Reconciler {
	r := &Reconciler{db: svc.db, store: svc.store, logger: logger, caps: caps, owner: owner, nodeID: nodeID}
	r.localAgent = func(ctx context.Context, envID string) (coreagent.Keepalive, bool) {
		if pool == nil {
			return coreagent.Keepalive{}, false
		}
		conn, ok := pool.AgentConnectionContext(ctx, envID)
		if !ok || conn == nil {
			return coreagent.Keepalive{}, false
		}
		return conn.Keepalive(), true
	}
	r.list = func(ctx context.Context, envID string) ([]containerObs, error) {
		return listContainers(ctx, pool, envID)
	}
	r.started = func(ctx context.Context, envID, containerID string) (time.Time, bool) {
		return containerStartedAt(ctx, pool, envID, containerID)
	}
	return r
}

// containerStartedAt inspects one container for State.StartedAt; ok is false when the
// pool, the inspect or the timestamp cannot say.
func containerStartedAt(ctx context.Context, pool *docker.ClientPool, envID, containerID string) (time.Time, bool) {
	if pool == nil {
		return time.Time{}, false
	}
	inspectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cli, err := pool.GetContext(inspectCtx, envID)
	if err != nil {
		return time.Time{}, false
	}
	res, err := cli.ContainerInspect(inspectCtx, containerID, client.ContainerInspectOptions{})
	if err != nil || res.Container.State == nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, res.Container.State.StartedAt)
	if err != nil || t.IsZero() || t.Year() < 2000 {
		return time.Time{}, false
	}
	return t, true
}

type envRow struct {
	id, name, connType string
	everConnected      bool
}

func (r *Reconciler) environments(ctx context.Context) ([]envRow, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, COALESCE(connection_type, ''), agent_last_seen
		FROM environments WHERE is_active = 1 LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []envRow
	for rows.Next() {
		var e envRow
		var seen sql.NullString
		if err := rows.Scan(&e.id, &e.name, &e.connType, &seen); err != nil {
			return nil, fmt.Errorf("scanning environment: %w", err)
		}
		e.everConnected = seen.Valid && seen.String != ""
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading environments: %w", err)
	}
	return out, nil
}

// Tick runs one reconcile pass. The coordinator calls it on the leader only.
func (r *Reconciler) Tick(ctx context.Context) {
	envs, err := r.environments(ctx)
	if err != nil {
		r.logger.Error("availability: reconcile could not list environments", "error", err)
		return
	}
	ping := time.Duration(coreSettings.ReadAgentSettingsContext(ctx, r.db).PingInterval) * time.Second
	if ping <= 0 {
		ping = time.Duration(coreSettings.DefaultAgentSettings().PingInterval) * time.Second
	}
	sem := make(chan struct{}, envConcurrency)
	var wg sync.WaitGroup
	for _, e := range envs {
		wg.Add(1)
		sem <- struct{}{}
		// goroutine lifecycle: bounded by the WaitGroup below, so Tick returns only when every environment is done.
		go func(e envRow) {
			defer wg.Done()
			defer func() { <-sem }()
			r.reconcileEnvironment(ctx, e, ping)
		}(e)
	}
	wg.Wait()
	if err := writeHeartbeat(ctx, r.db, time.Now()); err != nil {
		r.logger.Warn("availability: heartbeat write failed", "error", err)
	}
	r.markOrphanedSources(ctx, time.Now())
	r.maybePrune(ctx)
}

// markOrphanedSources turns unknown the open spans of every plugin subject type no loaded
// plugin declares any more: a disabled or uninstalled source reports nothing, and its
// subjects' last state must not keep counting as uptime.
func (r *Reconciler) markOrphanedSources(ctx context.Context, now time.Time) {
	types, err := r.store.OpenTypes(ctx)
	if err != nil {
		r.logger.Warn("availability: listing open subject types failed", "error", err)
		return
	}
	for _, t := range types {
		if t == SubjectContainer || t == SubjectEnvironment {
			continue
		}
		if r.caps != nil {
			if _, ok := r.caps.AvailabilitySource(t); ok {
				// Loaded, but a span its source stopped confirming no longer stands either.
				if _, err := r.store.MarkStale(ctx, t, now.Add(-StaleAfter), now); err != nil {
					r.logger.Warn("availability: marking stale plugin spans unknown failed", "subject_type", t, "error", err)
				}
				continue
			}
		}
		if _, err := r.store.MarkTypeUnknown(ctx, t, "source_unavailable", now); err != nil {
			r.logger.Warn("availability: marking an unloaded source unknown failed", "subject_type", t, "error", err)
		}
	}
}

func (r *Reconciler) reconcileEnvironment(ctx context.Context, e envRow, ping time.Duration) {
	now := time.Now()
	obs := envObs{Agent: e.connType == "agent", EverConnected: e.everConnected}
	listed := false
	var list []containerObs
	if obs.Agent {
		if ka, ok := r.localAgent(ctx, e.id); ok {
			obs.Connected, obs.Keepalive = true, ka
		} else if r.owner != nil {
			node, held, err := r.owner(ctx, e.id)
			if err != nil {
				// Without the lease this node cannot tell "held elsewhere" from "offline", and
				// recording either could be wrong: leave the environment as last recorded.
				r.logger.Warn("availability: reading the agent lease failed; environment left as recorded", "env", e.id, "error", err)
				return
			}
			if held && node != r.nodeID {
				obs.Connected, obs.Remote = true, true
			}
		}
	}
	if !obs.Agent || obs.Connected {
		list, obs.ListErr = r.list(ctx, e.id)
		listed = obs.ListErr == nil
	}
	status, detail := environmentStatus(obs, ping, now)
	envSub := Subject{EnvironmentID: e.id, Type: SubjectEnvironment, ID: e.id, Name: e.name}
	if _, err := r.store.Record(ctx, envSub, status, detail, now); err != nil {
		r.logger.Warn("availability: recording environment state failed", "env", e.id, "error", err)
	}
	var err error
	if listed {
		var started startedFunc
		if r.started != nil {
			started = func(ctx context.Context, containerID string) (time.Time, bool) {
				return r.started(ctx, e.id, containerID)
			}
		}
		err = reconcileContainers(ctx, r.store, e.id, list, now, started)
	} else {
		err = r.store.MarkUnknown(ctx, e.id, SubjectContainer, "environment_unreachable", now)
	}
	if err != nil {
		r.logger.Warn("availability: reconciling containers failed", "env", e.id, "error", err)
	}
}

// listContainers lists through the pool, which routes an agent another node holds over the
// node link, so the leader reads every environment whichever node its agent dialled.
func listContainers(ctx context.Context, pool *docker.ClientPool, envID string) ([]containerObs, error) {
	if pool == nil {
		return nil, fmt.Errorf("no docker pool")
	}
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cli, err := pool.GetContext(listCtx, envID)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	res, err := cli.ContainerList(listCtx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	out := make([]containerObs, 0, len(res.Items))
	for _, c := range res.Items {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, containerObs{
			ID: c.ID, Name: name, Project: c.Labels["com.docker.compose.project"],
			State: string(c.State), Status: c.Status,
		})
	}
	return out, nil
}

func (r *Reconciler) maybePrune(ctx context.Context) {
	r.mu.Lock()
	due := time.Since(r.lastPrune) >= pruneEvery
	if due {
		r.lastPrune = time.Now()
	}
	r.mu.Unlock()
	if !due {
		return
	}
	days := ReadRetentionDays(ctx, r.db)
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	n, err := r.store.Prune(ctx, cutoff, pruneBatch)
	if err != nil {
		r.logger.Error("availability: retention prune failed", "error", err)
		return
	}
	if n > 0 {
		r.logger.Info("availability: pruned spans past retention", "deleted", n, "retention_days", days)
	}
}

// RepairOnStart closes the open spans at the last heartbeat and opens unknown ones when
// McHarbor was away for more than two ticks, so the outage never reads as uptime.
func RepairOnStart(ctx context.Context, svc *Service, logger *slog.Logger) {
	beat, ok := readHeartbeat(ctx, svc.db)
	if !ok || svc.now().Sub(beat) <= 2*TickInterval {
		return
	}
	n, err := svc.store.RepairGap(ctx, beat)
	if err != nil {
		logger.Error("availability: repairing the monitoring gap failed", "error", err)
		return
	}
	if n > 0 {
		logger.Info("availability: marked the monitoring gap unknown", "spans", n, "since", formatTime(beat))
	}
}
