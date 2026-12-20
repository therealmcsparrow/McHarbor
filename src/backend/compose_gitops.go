// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !no_gitops

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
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
		module.Provide(r, gitops.PushRedeployKey)
		module.Provide(r, gitops.RepoKey)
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
			if err := module.Set[gitops.PushRedeployer](s, gitops.PushRedeployKey, gitopsPushRedeployer{svc: stackSvc}); err != nil {
				return err
			}
			authz := p.rbacSvc.DenyAware()
			if err := module.Set[gitops.RepoCreator](s, gitops.RepoKey, gitopsRepoCreator{
				repos: git.NewService(p.database, p.enc).WithAuthorizer(authz), vault: secrets.NewService(p.database, p.enc, authz)}); err != nil {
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

// gitopsPushRedeployer adapts the stacks service to GitOps push redeploys, which import neither.
type gitopsPushRedeployer struct {
	svc pushStacks
}

// pushStacks is the part of the stacks service a push redeploy uses, so the restore on a refused
// deploy can be tested with a fake. *stacks.Service satisfies it.
type pushStacks interface {
	TargetsMcHarbor(ctx context.Context, envID, name string) (bool, error)
	ComposeContent(ctx context.Context, name string) (string, error)
	EnvVars(ctx context.Context, name string) (map[string]string, error)
	Update(ctx context.Context, name string, req stacks.UpdateRequest) (*stacks.Stack, error)
	RedeployForBuild(ctx context.Context, envID, name string) error
}

// RedeployFromGit saves the compose file (and, when env is not nil, the variables) read from the
// pushed commit into the managed stack and redeploys it through the same path a build uses, so
// the stack's own refusals apply. A stack that runs McHarbor is refused before anything is saved,
// and a deploy a before-deploy hook refuses puts the previous files back, so a refusal leaves the
// stack exactly as it was. Any other failure keeps the new files and says so. actor is logged:
// the stacks service has no actor field.
//
// allowed is the stack's vault allow-list: a listed reference the variables add is recorded as a
// link by the system, since the push has no person behind it. Anything else is refused.
func (p gitopsPushRedeployer) RedeployFromGit(ctx context.Context, envID, name, actor, compose string, env map[string]string, allowed []string) error {
	slog.Info("gitops: redeploying a stack from a push", "stack", name, "actor", actor)
	self, err := p.svc.TargetsMcHarbor(ctx, envID, name)
	if err != nil {
		return fmt.Errorf("checking whether %s runs McHarbor: %w", name, err)
	}
	if self {
		return stacks.ErrStackTargetsSelf
	}
	previousCompose, err := p.svc.ComposeContent(ctx, name)
	if err != nil {
		return fmt.Errorf("reading the compose file of %s: %w", name, err)
	}
	var previousEnv map[string]string
	if env != nil {
		if previousEnv, err = p.svc.EnvVars(ctx, name); err != nil {
			return fmt.Errorf("reading the variables of %s: %w", name, err)
		}
	}
	st, err := p.svc.Update(ctx, name, stacks.UpdateRequest{Compose: &compose, EnvVars: env, AllowedSecrets: allowed})
	if err != nil {
		return fmt.Errorf("saving the files of %s: %w", name, err)
	}
	if st == nil {
		return fmt.Errorf("%w: %q", stacks.ErrStackNotFound, name)
	}
	err = p.svc.RedeployForBuild(ctx, envID, name)
	if err == nil {
		return nil
	}
	var refusal *stacks.HookRefusal
	if errors.As(err, &refusal) {
		restore := stacks.UpdateRequest{Compose: &previousCompose, AllowedSecrets: allowed}
		if env != nil {
			restore.EnvVars = previousEnv
		}
		if _, rerr := p.svc.Update(ctx, name, restore); rerr != nil {
			return fmt.Errorf("%w (and the previous files could not be put back, so the new files stay saved but not deployed: %w)", err, rerr)
		}
		return fmt.Errorf("refused, the stack is unchanged: %w", err)
	}
	return fmt.Errorf("the new files were saved but not deployed: %w", err)
}

// StackEnv returns the stack's stored variables, vault references included.
func (p gitopsPushRedeployer) StackEnv(ctx context.Context, name string) (map[string]string, error) {
	return p.svc.EnvVars(ctx, name)
}

// TargetsMcHarbor reports whether the stack runs McHarbor itself.
func (p gitopsPushRedeployer) TargetsMcHarbor(ctx context.Context, envID, name string) (bool, error) {
	return p.svc.TargetsMcHarbor(ctx, envID, name)
}

// gitopsRepoCreator adapts the git module and the vault to the repository half of the stack
// source creator in GitOps, which imports neither.
type gitopsRepoCreator struct {
	repos *git.Service
	vault *secrets.Service
}

// CreateRepo stores the credential as a global vault secret, then creates the repository linked
// to it; a failed create removes the secret it just made.
func (c gitopsRepoCreator) CreateRepo(ctx context.Context, userID string, in gitops.RepoImport) (*gitops.RepoCreated, error) {
	input := git.CreateRepoInput{Name: in.Name, URL: in.URL, Branch: in.Branch, AuthType: in.AuthType, AutoSync: false}
	secretID := ""
	if in.Credential != "" {
		kind := secrets.KindToken
		if in.AuthType == "basic" {
			kind = secrets.KindPassword
		}
		sec, _, err := c.vault.Create(ctx, userID, "", secrets.CreateRequest{
			Name: in.SecretName, Kind: kind, Scope: secrets.ScopeGlobal, Value: in.Credential,
			Description: "Git credential for " + in.Name,
		})
		if err != nil {
			return nil, fmt.Errorf("creating the Git credential secret: %w", err)
		}
		secretID = sec.ID
		input.CredentialRefSecretID = sec.ID
	}
	repo, err := c.repos.CreateRepo(ctx, userID, input)
	if err != nil {
		if secretID != "" {
			if derr := c.vault.Delete(context.WithoutCancel(ctx), secretID, true); derr != nil {
				slog.Error("removing the Git credential secret after a failed repository create failed", "secret_id", secretID, "error", derr)
			}
		}
		return nil, fmt.Errorf("creating repository %s: %w", in.Name, err)
	}
	return &gitops.RepoCreated{RepoID: repo.ID, SecretID: secretID}, nil
}

// RemoveRepo deletes the repository first, so its link no longer pins the secret, then the secret.
func (c gitopsRepoCreator) RemoveRepo(ctx context.Context, repoID, secretID string) error {
	if err := c.repos.DeleteRepo(ctx, repoID); err != nil && !errors.Is(err, git.ErrRepoNotFound) {
		return fmt.Errorf("deleting repository %s: %w", repoID, err)
	}
	if secretID == "" {
		return nil
	}
	if err := c.vault.Delete(ctx, secretID, true); err != nil {
		return fmt.Errorf("deleting the Git credential secret: %w", err)
	}
	return nil
}
