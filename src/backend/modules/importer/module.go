// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package importer stages stacks, registries and repositories from other tools and creates the chosen ones
// in McHarbor.
package importer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	gitc "github.com/therealmcsparrow/mcharbor/core/contracts/gitops"
	regc "github.com/therealmcsparrow/mcharbor/core/contracts/registries"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// purgeJob is the coordinator lease of the session purge: one node deletes expired sessions.
const purgeJob = "importer_purge"

// init registers the module. It creates stacks and imports their env through the stacks
// contracts, registries through the registries contract, Git sources through the gitops contract,
// copies data under the data root when that module is present, and records Swarm and Kubernetes
// stacks in whichever plugin declares a stack-import; it imports none of those modules or plugins.
func init() {
	module.Register(module.New("importer", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, coordinator.Key)
		module.Require(r, stacksc.ComposeKey)
		module.Require(r, stacksc.EnvImporterKey)
		module.Optional(r, regc.Key)
		module.Optional(r, gitc.Key)
		module.Optional(r, dr.Key)
		var (
			svc    *Service
			coord  *coordinator.Coordinator
			tmpDir string
			cancel context.CancelFunc = func() {}
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			coord = module.Need(s, coordinator.Key, &err)
			deployer := module.Need(s, stacksc.ComposeKey, &err)
			envImp := module.Need(s, stacksc.EnvImporterKey, &err)
			if err != nil {
				return err
			}
			registries, _ := module.Lookup(s, regc.Key)
			gitOps, _ := module.Lookup(s, gitc.Key)
			root, _ := module.Lookup(s, dr.Key)
			tmpDir = filepath.Join(app.Config.DataDir, "importer-uploads")
			dockerFor := poolDocker(app.DockerPool)
			var plugins PluginRoutes
			if app.PluginRoutes != nil {
				plugins = app.PluginRoutes
			}
			svc = NewService(Deps{
				Store: &store{db: app.DB, enc: app.Encryption},
				Sources: map[string]Source{
					SourceDockge:          folderSource{kind: SourceDockge, docker: dockerFor, reader: NewHelperFolder},
					SourceArcane:          folderSource{kind: SourceArcane, docker: dockerFor, reader: NewHelperFolder},
					SourcePortainer:       portainerAPISource{policy: egress.Policy{}},
					SourcePortainerBackup: portainerBackupSource{tmpDir: tmpDir},
				},
				Deployer: deployer, Env: envImp, Registries: registries, GitOps: gitOps, DataRoot: root,
				Docker: dockerFor, Folder: NewHelperFolder, Copier: helperCopier{docker: dockerFor},
				Authz: app.RBACService.DenyAware(), Log: app.Logger,
				StackImports: plugincaps.Default.StackImporters, Plugins: plugins,
			})
			Mount(app, NewHandler(app, svc, tmpDir))
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if demo.Active() {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			// goroutine lifecycle: Run returns when OnStop cancels ctx.
			go coord.Run(ctx, purgeJob, 10*time.Minute, svc.Purge)
			// goroutine lifecycle: the sweep loop returns when OnStop cancels ctx. Every node
			// sweeps its own disk, because an upload lands on the node that received it.
			go sweepLoop(ctx, tmpDir)
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			return nil
		})
		return nil
	}))
}

// poolDocker returns the per-environment Docker client the importer reads through.
func poolDocker(pool *docker.ClientPool) func(context.Context, string) (DockerAPI, error) {
	return func(ctx context.Context, envID string) (DockerAPI, error) {
		if pool == nil {
			return nil, errors.New("no Docker client pool")
		}
		cli, err := pool.GetContext(ctx, envID)
		if err != nil {
			return nil, fmt.Errorf("docker connection failed: %w", err)
		}
		return cli, nil
	}
}

// sweepLoop removes upload and database temp files older than an hour, the ones a crash left.
func sweepLoop(ctx context.Context, dir string) {
	t := time.NewTicker(15 * time.Minute)
	defer t.Stop()
	for {
		sweepTemp(dir, time.Now().Add(-uploadLeftoverAge))
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// sweepTemp deletes files in dir modified before cutoff and returns how many it removed.
func sweepTemp(dir string, cutoff time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() || info.ModTime().After(cutoff) {
			continue
		}
		if os.Remove(filepath.Join(dir, e.Name())) == nil {
			removed++
		}
	}
	return removed
}

// helperCopier copies a folder with a started helper that binds the source read-only and the
// stack's data folder read-write; the destination path is passed as an argument, never parsed.
type helperCopier struct {
	docker func(context.Context, string) (DockerAPI, error)
}

// copySpec is the helper that copies src into rel below the stack's data folder: the data folder
// itself is the only writable bind, and rel (cleaned, relative, no "..") is created inside it,
// so a nested bind such as ./data/db gets its missing parents and nothing outside is reachable.
func copySpec(img, src, dataDir, rel string) (helperctr.Spec, []string, error) {
	srcClean, err := checkHostPath(src)
	if err != nil {
		return helperctr.Spec{}, nil, err
	}
	dirClean, err := checkHostPath(dataDir)
	if err != nil {
		return helperctr.Spec{}, nil, err
	}
	rel = path.Clean(strings.TrimPrefix(filepath.ToSlash(rel), "./"))
	target := "/dst"
	if rel != "." {
		if !safeRelName(rel) {
			return helperctr.Spec{}, nil, fmt.Errorf("%w: %s lies outside the stack folder", ErrPathRefused, rel)
		}
		target += "/" + rel
	}
	spec := helperctr.Spec{Purpose: helperPurpose, Image: img, Binds: []helperctr.Bind{
		{Source: srcClean, Target: "/src"}, {Source: dirClean, Target: "/dst", Writable: true},
	}}
	return spec, []string{"sh", "-c", `mkdir -p "$1" && cp -a /src/. "$1"/`, "sh", target}, nil
}

// Copy runs cp -a from src into rel below dataDir on the environment.
func (c helperCopier) Copy(ctx context.Context, envID, src, dataDir, rel string) error {
	d, err := c.docker(ctx, envID)
	if err != nil {
		return err
	}
	img, err := helperctr.Resolve(ctx, d)
	if err != nil {
		return err
	}
	spec, cmd, err := copySpec(img, src, dataDir, rel)
	if err != nil {
		return err
	}
	code, out, err := helperctr.Run(ctx, d, spec, cmd)
	if err != nil {
		return fmt.Errorf("copying %s: %w", src, err)
	}
	if code != 0 {
		return fmt.Errorf("copying %s exited %s: %s", src, strconv.FormatInt(code, 10), out)
	}
	return nil
}
