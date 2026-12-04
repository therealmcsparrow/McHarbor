// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	dockerclient "github.com/moby/moby/client"

	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// syftSweepDelay lets agents reconnect after a restart before their daemons are swept,
// since a runner left behind on an agent's builder is exactly what the sweep is for.
const syftSweepDelay = 2 * time.Minute

// syftSweeper is the slice of the Docker client the leftover sweep needs.
type syftSweeper interface {
	ContainerList(ctx context.Context, opts dockerclient.ContainerListOptions) (dockerclient.ContainerListResult, error)
	ContainerRemove(ctx context.Context, id string, opts dockerclient.ContainerRemoveOptions) (dockerclient.ContainerRemoveResult, error)
}

// sweepSyftArchives removes the image archives a run killed mid-way left in dir. Nothing
// else writes that pattern and no run is in flight at startup, so every match is a leftover.
func sweepSyftArchives(dir string) int {
	if dir == "" {
		dir = os.TempDir()
	}
	matches, err := filepath.Glob(filepath.Join(dir, syftArchivePattern))
	if err != nil {
		slog.Warn("sbom: listing leftover syft archives failed", "error", err)
		return 0
	}
	removed := 0
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			slog.Warn("sbom: removing a leftover syft archive failed", "file", filepath.Base(m), "error", err)
			continue
		}
		removed++
	}
	return removed
}

// sweepSyftContainers removes the labelled runners on one daemon created more than maxAge
// ago. A run never outlives its own timeout, so anything older is orphaned, while a younger
// one may be another cluster node's run in progress and is left alone.
func sweepSyftContainers(ctx context.Context, cli syftSweeper, now time.Time, maxAge time.Duration) (int, error) {
	listCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	res, err := cli.ContainerList(listCtx, dockerclient.ContainerListOptions{All: true,
		Filters: make(dockerclient.Filters).Add("label", syftRunnerLabel+"=true")})
	if err != nil {
		return 0, fmt.Errorf("listing syft runners: %w", err)
	}
	removed := 0
	for _, c := range res.Items {
		if now.Sub(time.Unix(c.Created, 0)) <= maxAge {
			continue
		}
		rmCtx, rmCancel := context.WithTimeout(ctx, docker.CallTimeout)
		_, err := cli.ContainerRemove(rmCtx, c.ID, dockerclient.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		rmCancel()
		if err != nil {
			slog.Warn("sbom: removing a leftover syft runner failed", "container", c.ID, "error", err)
			continue
		}
		removed++
	}
	return removed, nil
}

// startSyftSweep removes this host's leftover archives now and, after syftSweepDelay, the
// stale runner containers on every active environment, one at a time in the background.
func startSyftSweep(ctx context.Context, db *sql.DB, pool *docker.ClientPool, logger *slog.Logger) {
	if n := sweepSyftArchives(""); n > 0 {
		logger.Info("sbom: removed leftover syft image archives", "count", n)
	}
	if coredemo.Active() || db == nil || pool == nil {
		return
	}
	// goroutine lifecycle: ends when ctx (the app's lifetime) is done or the one pass finishes.
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(syftSweepDelay):
		}
		envs, err := activeEnvironmentIDs(ctx, db)
		if err != nil {
			logger.Warn("sbom: listing environments for the syft runner sweep failed", "error", err)
			return
		}
		for _, envID := range envs {
			if ctx.Err() != nil {
				return
			}
			cli, err := pool.GetContext(ctx, envID)
			if err != nil {
				logger.Debug("sbom: environment unreachable for the syft runner sweep", "environment_id", envID, "error", err)
				continue
			}
			n, err := sweepSyftContainers(ctx, cli, time.Now(), defaultSyftTimeout)
			if err != nil {
				logger.Debug("sbom: syft runner sweep failed", "environment_id", envID, "error", err)
				continue
			}
			if n > 0 {
				logger.Info("sbom: removed leftover syft runners", "environment_id", envID, "count", n)
			}
		}
	}()
}

func activeEnvironmentIDs(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT id FROM environments WHERE is_active = 1 ORDER BY id LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("sbom: closing the environment rows failed", "error", cerr)
		}
	}()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
