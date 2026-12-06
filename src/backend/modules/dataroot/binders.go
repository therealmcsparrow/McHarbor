// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
)

// binderListTimeout bounds the container list one gate or plan lookup reads.
const binderListTimeout = 30 * time.Second

// BackupPlansUnknown is stored as an item's plan list when the lookup failed before the repoint,
// so gate G6 keeps the old copy instead of reading "no plan" as "no backup owed".
const BackupPlansUnknown = "?"

// binder is one container on an environment and the host paths it mounts.
type binder struct {
	ID      string
	Name    string
	Sources []string
}

// binderLister lists every container on an environment, stopped ones included.
type binderLister func(ctx context.Context, envID string) ([]binder, error)

// dockerBinders reads the containers through the environment's Docker client, so an agent
// environment answers through its transport like any other Docker call.
func dockerBinders(pool *coredocker.ClientPool) binderLister {
	return func(ctx context.Context, envID string) ([]binder, error) {
		if pool == nil {
			return nil, fmt.Errorf("no docker pool for %s", envID)
		}
		cli, err := pool.GetContext(ctx, envID)
		if err != nil {
			return nil, fmt.Errorf("docker client for %s: %w", envID, err)
		}
		ctx, cancel := context.WithTimeout(ctx, binderListTimeout)
		defer cancel()
		res, err := cli.ContainerList(ctx, dockerclient.ContainerListOptions{All: true})
		if err != nil {
			return nil, fmt.Errorf("listing containers on %s: %w", envID, err)
		}
		out := make([]binder, 0, len(res.Items))
		for _, c := range res.Items {
			b := binder{ID: c.ID}
			if len(c.Names) > 0 {
				b.Name = strings.TrimPrefix(c.Names[0], "/")
			}
			for _, m := range c.Mounts {
				if m.Source != "" {
					b.Sources = append(b.Sources, path.Clean(filepath.ToSlash(m.Source)))
				}
			}
			out = append(out, b)
		}
		return out, nil
	}
}

// bindersUnder keeps the containers that mount prefix or anything beneath it.
func bindersUnder(bs []binder, prefix string) []binder {
	var out []binder
	for _, b := range bs {
		for _, src := range b.Sources {
			if src == prefix || under(src, prefix) {
				out = append(out, b)
				break
			}
		}
	}
	return out
}

// backupPlansUnder names the backup plans of the containers that bind folder, by their current
// IDs: a plan is keyed by container ID, and the repoint's recreate changes it.
func (s *Service) backupPlansUnder(ctx context.Context, envID, folder string) (string, error) {
	if s.plans == nil {
		return "", nil
	}
	if s.binders == nil {
		return BackupPlansUnknown, fmt.Errorf("no container lister for %s", envID)
	}
	bs, err := s.binders(ctx, envID)
	if err != nil {
		return BackupPlansUnknown, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, b := range bindersUnder(bs, folder) {
		id, ok, err := backup.PlanOf(ctx, s.plans, envID, b.ID)
		if err != nil {
			return BackupPlansUnknown, err
		}
		if ok && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return strings.Join(ids, ","), nil
}

// planIDs splits a stored plan list; empty means none.
func planIDs(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}
