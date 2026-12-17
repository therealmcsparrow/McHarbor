// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package bootstrap

import (
	"context"

	"database/sql"
	"errors"
	"fmt"
	"github.com/moby/moby/api/pkg/authconfig"
	mobyregistry "github.com/moby/moby/api/types/registry"
	dockerclient "github.com/moby/moby/client"
	"strings"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/registrytags"
	"github.com/therealmcsparrow/mcharbor/modules/containers"
	"github.com/therealmcsparrow/mcharbor/modules/environments"
	"github.com/therealmcsparrow/mcharbor/modules/images"
	"github.com/therealmcsparrow/mcharbor/modules/registry"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
)

// containerUpdateTargets adapts the containers, images and environments modules
// to the update runner, which imports none of them.
type containerUpdateTargets struct {
	pool       *docker.ClientPool
	envs       *environments.Service
	containers *containers.Service
	images     *images.Service
	registries *registry.Service
	tags       registrytags.Client
}

// NewContainerUpdateTargets builds the runner's view of environments and containers. It
// stays a bridge: one UpdateTargets joins four providers (environments, containers, images,
// registry), and Apply alone needs two of them, so splitting it would invent one contract
// per provider with the update runner as the only consumer.
func NewContainerUpdateTargets(pool *docker.ClientPool, agentPool *coreagent.AgentPool, db *sql.DB, dataDir string, enc *encryption.Service) updates.UpdateTargets {
	return containerUpdateTargets{
		pool:       pool,
		registries: registry.NewService(db, enc),
		envs:       environments.NewService(db, pool, agentPool, enc),
		containers: containers.NewService(pool, db, dataDir, enc),
		images:     images.NewService(pool),
	}
}

func (t containerUpdateTargets) Environments(ctx context.Context) ([]updates.TargetEnvironment, error) {
	list, err := t.envs.ListContext(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]updates.TargetEnvironment, 0, len(list))
	for _, e := range list {
		if e.IsActive {
			out = append(out, updates.TargetEnvironment{ID: e.ID, Name: e.Name})
		}
	}
	return out, nil
}

func (t containerUpdateTargets) Containers(ctx context.Context, envID string) ([]updates.TargetContainer, error) {
	list, err := t.containers.List(ctx, envID, true)
	if err != nil {
		return nil, err
	}
	out := make([]updates.TargetContainer, 0, len(list))
	for _, c := range list {
		name := strings.TrimPrefix(firstOr(c.Names, c.ID), "/")
		// The runner works with no user behind it, which selfguard reads as the
		// system and allows, so McHarbor's own containers and the agent are
		// marked here and never offered to a policy.
		protected := docker.ClassifySummary(c.ID, c.Names, c.Image, c.Labels) != docker.SelfTargetNone ||
			docker.IsAgentContainer(c.Names, c.Image, c.Labels)
		out = append(out, updates.TargetContainer{ID: c.ID, Name: name, Image: c.Image, Protected: protected})
	}
	return out, nil
}

func (t containerUpdateTargets) Candidate(ctx context.Context, envID, containerID string) (updates.ImageCandidate, error) {
	results, err := t.containers.CheckImageUpdates(ctx, envID, []string{containerID})
	if err != nil {
		return updates.ImageCandidate{}, err
	}
	if len(results) == 0 {
		return updates.ImageCandidate{}, errors.New("container not found")
	}
	r := results[0]
	if r.Error != "" {
		return updates.ImageCandidate{}, errors.New(r.Error)
	}
	return updates.ImageCandidate{CurrentDigest: r.CurrentDigest, RemoteDigest: r.RemoteDigest, UpdateAvailable: r.UpdateAvailable}, nil
}

func (t containerUpdateTargets) Apply(ctx context.Context, envID, containerID, image string, opts updates.ApplyOptions) error {
	if opts.Recreate {
		req := docker.RecreateRequest{Image: image, PullImage: true}
		if opts.Health == nil {
			_, err := t.containers.Recreate(ctx, envID, containerID, req)
			return err
		}
		_, err := t.containers.RecreateWithHealthGate(ctx, envID, containerID, req,
			containers.HealthGate{Timeout: opts.Health.Timeout, Settle: opts.Health.Settle})
		return rolledBack(err)
	}
	if image == "" {
		info, err := t.containers.Inspect(ctx, envID, containerID)
		if err != nil {
			return fmt.Errorf("inspecting container: %w", err)
		}
		if info.Config == nil || info.Config.Image == "" {
			return errors.New("container has no image reference")
		}
		image = info.Config.Image
	}
	_, err := t.images.Pull(ctx, envID, images.PullRequest{Image: image})
	return err
}

// rolledBack turns the containers module's health-gate refusal into the runner's own error
// type, so neither module imports the other; any other error passes through unchanged.
func rolledBack(err error) error {
	var gateErr *containers.HealthGateError
	if !errors.As(err, &gateErr) {
		return err
	}
	out := &updates.RolledBackError{
		Outcome: string(gateErr.Result.Outcome), Detail: gateErr.Result.Detail, Restored: gateErr.RolledBack(),
	}
	if gateErr.RestoreErr != nil {
		out.RestoreError = gateErr.RestoreErr.Error()
	}
	return out
}

// credentials finds the stored registry for repo's host; anonymous when none matches.
func (t containerUpdateTargets) credentials(ctx context.Context, repo string) (registrytags.Repository, registrytags.Credentials, error) {
	r, err := registrytags.ParseRepository(repo)
	if err != nil {
		return r, registrytags.Credentials{}, err
	}
	user, pass, found, err := t.registries.CredentialsForHost(ctx, r.Host)
	if err != nil || !found {
		return r, registrytags.Credentials{}, err
	}
	return r, registrytags.Credentials{Username: user, Password: pass}, nil
}

func (t containerUpdateTargets) Tags(ctx context.Context, repo string) ([]string, error) {
	r, creds, err := t.credentials(ctx, repo)
	if err != nil {
		return nil, err
	}
	return t.tags.ListTags(ctx, r, creds)
}

func (t containerUpdateTargets) Resolve(ctx context.Context, envID, image string) (string, error) {
	repo, _, _ := strings.Cut(image, "@")
	if i := strings.LastIndex(repo, ":"); i > strings.LastIndex(repo, "/") {
		repo = repo[:i]
	}
	r, creds, err := t.credentials(ctx, repo)
	if err != nil {
		return "", err
	}
	auth := ""
	if creds.Username != "" || creds.Password != "" {
		auth, err = authconfig.Encode(mobyregistry.AuthConfig{Username: creds.Username, Password: creds.Password, ServerAddress: r.Host})
		if err != nil {
			return "", fmt.Errorf("encoding registry auth: %w", err)
		}
	}
	cli, err := t.pool.GetContext(ctx, envID)
	if err != nil {
		return "", err
	}
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	info, err := cli.DistributionInspect(callCtx, image, dockerclient.DistributionInspectOptions{EncodedRegistryAuth: auth})
	if err != nil {
		return "", fmt.Errorf("inspecting %s: %w", image, err)
	}
	return string(info.Descriptor.Digest), nil
}

func firstOr(list []string, fallback string) string {
	if len(list) > 0 {
		return list[0]
	}
	if len(fallback) > 12 {
		return fallback[:12]
	}
	return fallback
}
