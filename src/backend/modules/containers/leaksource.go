// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// leakConcurrency is how many containers one environment is read from at once: a one-shot call
// over an agent costs seconds, so the reads run side by side, never in a loop.
const leakConcurrency = 8

// leakLogMax is the most log text read per container per run, since its cursor.
const leakLogMax int64 = 2 << 20

// leakCallTimeout bounds one Docker call of the leak sources.
const leakCallTimeout = 30 * time.Second

// leakEnv is one Docker environment the leak sources visit.
type leakEnv struct {
	id    string
	agent bool
}

// leakContainer is one container as the leak sources see it.
type leakContainer struct {
	id, name, stack string
	running         bool
}

// leakDocker is the Docker access the leak sources need, so a test can stand in for the daemon.
type leakDocker interface {
	environments(ctx context.Context) ([]leakEnv, error)
	containers(ctx context.Context, envID string) ([]leakContainer, error)
	env(ctx context.Context, envID, id string) ([]string, error)
	logs(ctx context.Context, envID, id, since string, limit int64) (logRead, error)
}

// errLeakContainerGone is a container removed between the list and the read: an ordinary race, not a
// source failure, so it is skipped and the rest of the run counts as complete.
var errLeakContainerGone = errors.New("container removed during the leak scan")

// poolDocker reads through the shared client pool, over the agent transport where there is one.
type poolDocker struct {
	pool *docker.ClientPool
	db   *sql.DB
}

func (p poolDocker) dockerEnvironmentIDs(ctx context.Context) ([]string, error) {
	rows, err := p.db.QueryContext(ctx, // No LIMIT: an environment left out of the sweep is never scanned
		"SELECT id FROM environments WHERE is_active = 1 AND COALESCE(orchestrator_type, 'docker') = 'docker' ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("listing environments for the leak scan: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading an environment for the leak scan: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing environments for the leak scan: %w", err)
	}
	return ids, nil
}

func (p poolDocker) environments(ctx context.Context) ([]leakEnv, error) {
	ids, err := p.dockerEnvironmentIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]leakEnv, 0, len(ids))
	for _, id := range ids {
		out = append(out, leakEnv{id: id, agent: p.pool.IsAgentEnvContext(ctx, id)})
	}
	return out, nil
}

func (p poolDocker) containers(ctx context.Context, envID string) ([]leakContainer, error) {
	cli, err := p.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("connecting to environment %s: %w", envID, err)
	}
	ctx, cancel := context.WithTimeout(ctx, leakCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("listing containers in %s: %w", envID, err)
	}
	out := make([]leakContainer, 0, len(res.Items))
	for _, c := range res.Items {
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, leakContainer{id: c.ID, name: name, stack: c.Labels["com.docker.compose.project"], running: c.State == "running"})
	}
	return out, nil
}

func (p poolDocker) env(ctx context.Context, envID, id string) ([]string, error) {
	cli, err := p.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("connecting to environment %s: %w", envID, err)
	}
	ctx, cancel := context.WithTimeout(ctx, leakCallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return nil, errLeakContainerGone
	}
	if err != nil {
		return nil, fmt.Errorf("inspecting container %s: %w", id, err)
	}
	if res.Container.Config == nil {
		return nil, nil
	}
	return res.Container.Config.Env, nil
}

func (p poolDocker) logs(ctx context.Context, envID, id, since string, limit int64) (logRead, error) {
	cli, err := p.pool.GetContext(ctx, envID)
	if err != nil {
		return logRead{}, fmt.Errorf("connecting to environment %s: %w", envID, err)
	}
	ctx, cancel := context.WithTimeout(ctx, leakCallTimeout)
	defer cancel()
	info, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return logRead{}, errLeakContainerGone
	}
	if err != nil {
		return logRead{}, fmt.Errorf("inspecting container %s: %w", id, err)
	}
	reader, err := cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Timestamps: true, Since: since})
	if err != nil {
		return logRead{}, fmt.Errorf("reading logs of %s: %w", id, err)
	}
	defer func() { closeutil.Report(reader.Close(), "container logs") }()
	read, err := readLogStream(reader, limit, info.Container.Config != nil && info.Container.Config.Tty)
	if err != nil {
		return logRead{}, fmt.Errorf("reading logs of %s: %w", id, err)
	}
	return read, nil
}

// logRead is one bounded read of a container log.
type logRead struct {
	stdout, stderr []byte
	// truncated says the log held more than the limit: only what was read may move the cursor.
	truncated bool
}

// readLogStream reads at most limit bytes of the daemon's log stream (multiplexed unless tty) and
// tells a cut read from a complete one by the raw byte count, before demultiplexing strips the
// frame headers and drops a frame cut short. A cut tty stream loses its last, partial line.
func readLogStream(r io.Reader, limit int64, tty bool) (logRead, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return logRead{}, err
	}
	var out logRead
	if int64(len(raw)) > limit {
		out.truncated = true
		raw = raw[:limit]
	}
	if tty {
		if out.truncated {
			raw = raw[:bytes.LastIndexByte(raw, '\n')+1]
		}
		out.stdout = raw
		return out, nil
	}
	demuxed := docker.DemuxDockerStream(raw)
	out.stdout, out.stderr = []byte(demuxed.Stdout), []byte(demuxed.Stderr)
	return out, nil
}

// forEachContainer runs fn for each container of every environment the scope reads, eight at a
// time per environment. An environment that cannot be reached is collected and the rest go on.
func forEachContainer(ctx context.Context, d leakDocker, scope leakscanc.Scope, fn func(ctx context.Context, env leakEnv, c leakContainer) error) error {
	envs, err := d.environments(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, env := range envs {
		if !scope.Reads(env.id, env.agent) {
			continue
		}
		list, err := d.containers(ctx, env.id)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		sem := make(chan struct{}, leakConcurrency)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var stop error
		for _, c := range list {
			mu.Lock()
			halted := stop != nil
			mu.Unlock()
			if halted {
				break
			}
			sem <- struct{}{}
			wg.Add(1)
			// goroutine lifecycle: one container read, joined by wg.Wait below.
			go func(c leakContainer) {
				defer wg.Done()
				defer func() { <-sem }()
				if err := fn(ctx, env, c); err != nil {
					mu.Lock()
					if errors.Is(err, leakscanc.ErrBudget) || ctx.Err() != nil {
						if stop == nil {
							stop = err
						}
					} else {
						failures = append(failures, err)
					}
					mu.Unlock()
				}
			}(c)
		}
		wg.Wait()
		if stop != nil {
			return stop
		}
	}
	return errors.Join(failures...)
}

// containerEnvLeakSource hands the leak scan each container's environment, one chunk per
// variable, so a delivered reference can be told from a pasted literal by its variable name.
type containerEnvLeakSource struct{ docker leakDocker }

// Kind implements leakscanc.Source.
func (containerEnvLeakSource) Kind() string { return leakscanc.KindContainerEnv }

// Scan implements leakscanc.Source.
func (l containerEnvLeakSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	return forEachContainer(ctx, l.docker, scope, func(ctx context.Context, env leakEnv, c leakContainer) error {
		vars, err := l.docker.env(ctx, env.id, c.id)
		if errors.Is(err, errLeakContainerGone) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, kv := range vars {
			key, value, _ := strings.Cut(kv, "=")
			if err := emit(leakscanc.Chunk{
				EnvironmentID: env.id, ResourceType: "container", ResourceID: c.name, ResourceName: c.name,
				Location: key, Field: key, Stack: c.stack, Text: []byte(value),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// containerLogLeakSource hands the leak scan each running container's log since its cursor, at
// most 2 MiB a run. Over an agent environment it is opt-in: the bytes cross the agent link.
type containerLogLeakSource struct {
	docker leakDocker
	now    func() time.Time
}

// Kind implements leakscanc.Source.
func (containerLogLeakSource) Kind() string { return leakscanc.KindContainerLogs }

// Scan implements leakscanc.Source.
func (l containerLogLeakSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	limit := leakLogMax
	if scope.MaxBytes > 0 {
		limit = scope.MaxBytes
	}
	return forEachContainer(ctx, l.docker, scope, func(ctx context.Context, env leakEnv, c leakContainer) error {
		if !c.running {
			return nil
		}
		key := env.id + "/" + c.name
		since := ""
		if scope.Cursor != nil {
			since = scope.Cursor(ctx, key)
		}
		started := l.now().UTC()
		read, err := l.docker.logs(ctx, env.id, c.id, since, limit)
		if errors.Is(err, errLeakContainerGone) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, stream := range []struct {
			name string
			text []byte
		}{{"stdout", read.stdout}, {"stderr", read.stderr}} {
			if len(stream.text) == 0 {
				continue
			}
			// The container's id (not its name) is the resource, so the log viewer link selects it; a
			// log is history, so a recreated container's log is a new place anyway.
			if err := emit(leakscanc.Chunk{
				EnvironmentID: env.id, ResourceType: "container", ResourceID: c.id, ResourceName: c.name,
				Location: stream.name, Stack: c.stack, History: true, Timestamps: true, Text: stream.text,
			}); err != nil {
				return err
			}
		}
		// A complete read moves the cursor to when it started. A cut read moves it only to the newest
		// line it holds, so the rest is read next run; that line is read twice and its finding dedupes.
		next := started
		if read.truncated {
			if newest := lastLogTime(read.stdout, read.stderr); !newest.IsZero() {
				next = newest
			}
		}
		if scope.SetCursor != nil {
			return scope.SetCursor(ctx, key, next.Format(time.RFC3339Nano))
		}
		return nil
	})
}

// lastLogTime is the newest line timestamp in the streams, so a truncated read resumes after it.
func lastLogTime(streams ...[]byte) time.Time {
	var newest time.Time
	for _, s := range streams {
		trimmed := bytes.TrimRight(s, "\n")
		start := bytes.LastIndexByte(trimmed, '\n') + 1
		line := trimmed[start:]
		if end := bytes.IndexByte(line, ' '); end > 0 {
			if ts, err := time.Parse(time.RFC3339Nano, string(line[:end])); err == nil && ts.After(newest) {
				newest = ts
			}
		}
	}
	return newest
}

// registerLeakSources gives the leak scan the container env and container log sources.
func registerLeakSources(pool *docker.ClientPool, db *sql.DB) {
	d := poolDocker{pool: pool, db: db}
	leakscanc.Register(containerEnvLeakSource{docker: d})
	leakscanc.Register(containerLogLeakSource{docker: d, now: time.Now})
}
