// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !no_gitops

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/bootstrap"
	"github.com/therealmcsparrow/mcharbor/modules/configsync"
	"github.com/therealmcsparrow/mcharbor/modules/git"
	"github.com/therealmcsparrow/mcharbor/modules/gitops"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
)

// init registers the GitOps wiring: write-back over the stacks and git modules, and the
// stack backup over the config-as-code engine. A build tagged no_gitops leaves the gitops
// module out and this file with it.
func init() {
	module.Register(module.New("wiring.gitops", func(r module.Registrar) error {
		module.Require(r, platformKey)
		module.Require(r, stacks.ServiceKey)
		module.Provide(r, gitops.WritebackKey)
		module.Provide(r, gitops.ConfigBackupKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			p := module.Need(s, platformKey, &err)
			stackSvc := module.Need(s, stacks.ServiceKey, &err)
			if err != nil {
				return err
			}
			if err := module.Set(s, gitops.WritebackKey, gitops.NewWritebackDeps(
				stacks.NewService(p.database, p.dockerPool, p.cfg.DataDir, p.enc, stacks.WithDeployHub(p.deployHub)), git.NewService(p.database, p.enc))); err != nil {
				return err
			}
			return module.Set[gitops.ConfigBackupDeps](s, gitops.ConfigBackupKey, gitopsConfigBackup{
				engine: bootstrap.NewStackConfigEngine(p.app, stackSvc), repos: git.NewService(p.database, p.enc)})
		})
		return nil
	}))
}

// gitopsConfigBackup adapts the config-as-code engine and the git module to the stack
// backup in GitOps, which imports neither. Its engine holds only the Stack kind, so the
// backup exports and restores stacks and nothing else, through the same exporter and
// redaction (secrets become ${secret:NAME}) the Configuration as code page uses.
type gitopsConfigBackup struct {
	engine *configsync.Service
	repos  *git.Service
}

// ExportStacks renders the stacks of environmentID (every environment when it is empty) as
// one YAML document each in stacks/<name>.yaml. A scheduled run has no caller, so the export is
// narrowed only by the plan's own scope, never by anyone's permissions.
func (g gitopsConfigBackup) ExportStacks(ctx context.Context, environmentID string) ([]gitops.ConfigFile, error) {
	docs, err := g.engine.Export(ctx, []string{bootstrap.StackKindName}, func(_ context.Context, envID string, _ rbac.Permission) (bool, error) {
		return environmentID == "" || envID == environmentID, nil
	})
	if err != nil {
		return nil, err
	}
	encoded, err := configsync.EncodeFiles(docs, g.engine.Dir)
	if err != nil {
		return nil, err
	}
	files := make([]gitops.ConfigFile, 0, len(encoded))
	for _, f := range encoded {
		files = append(files, gitops.ConfigFile{Name: f.Name, Data: f.Data})
	}
	return files, nil
}

func decodeConfigFiles(files []gitops.ConfigFile) ([]configsync.Doc, error) {
	var docs []configsync.Doc
	for _, f := range files {
		part, err := configsync.DecodeStream(f.Data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		docs = append(docs, part...)
	}
	return docs, nil
}

func asAuthorizer(can gitops.ConfigAuthorizer) configsync.Authorizer {
	return func(ctx context.Context, envID string, perm rbac.Permission) (bool, error) {
		return can(ctx, envID, string(perm))
	}
}

// PlanConfig compares a commit's documents with the current stacks.
func (g gitopsConfigBackup) PlanConfig(ctx context.Context, files []gitops.ConfigFile, prune bool, can gitops.ConfigAuthorizer) (any, error) {
	docs, err := decodeConfigFiles(files)
	if err != nil {
		return nil, err
	}
	return g.engine.Plan(ctx, docs, prune, asAuthorizer(can))
}

// ApplyConfig applies the reviewed plan, mapping the engine's refusals onto the module's sentinels.
func (g gitopsConfigBackup) ApplyConfig(ctx context.Context, files []gitops.ConfigFile, prune bool, fingerprint string,
	can gitops.ConfigAuthorizer, audit func(gitops.ConfigApplyStep)) (*gitops.ConfigApplyOutcome, error) {
	docs, err := decodeConfigFiles(files)
	if err != nil {
		return nil, err
	}
	res, err := g.engine.Apply(ctx, docs, prune, fingerprint, asAuthorizer(can), func(k configsync.Kind, r configsync.StepResult) {
		id := r.EntityID
		if id == "" {
			id = r.ID
		}
		audit(gitops.ConfigApplyStep{Kind: k.AuditEntity(), Action: r.Action, Name: r.Name, EntityID: id, EnvironmentID: r.EnvironmentID, Status: r.Status})
	})
	switch {
	case errors.Is(err, configsync.ErrStalePlan):
		return nil, gitops.ErrConfigStalePlan
	case errors.Is(err, configsync.ErrPlanInvalid):
		return nil, gitops.ErrConfigPlanInvalid
	case err != nil:
		return nil, err
	}
	return &gitops.ConfigApplyOutcome{Applied: res.Applied, Skipped: res.Skipped, Failed: res.Failed, Result: res}, nil
}

// RemoteAccess returns the repository URL, go-git auth and API token read through the vault.
func (g gitopsConfigBackup) RemoteAccess(ctx context.Context, repoID string) (string, transport.AuthMethod, string, error) {
	return g.repos.RemoteAccess(ctx, repoID)
}
