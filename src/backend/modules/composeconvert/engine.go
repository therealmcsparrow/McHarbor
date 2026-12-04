// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"context"
	"fmt"
	"sort"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/composegen"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// Engine is the slice of Docker this module drives; the pool-backed implementation reaches
// remote environments through the agent transport like every other module.
type Engine interface {
	Inspect(ctx context.Context, envID, id string) (container.InspectResponse, error)
	ImageDefaults(ctx context.Context, envID, ref string) *composegen.ImageDefaults
	Rename(ctx context.Context, envID, id, name string) error
	Stop(ctx context.Context, envID, id string) error
	Start(ctx context.Context, envID, id string) error
	// Remove deletes a container but never its volumes.
	Remove(ctx context.Context, envID, id string) error
}

type dockerEngine struct{ pool *docker.ClientPool }

// NewDockerEngine returns an Engine backed by the environment client pool.
func NewDockerEngine(pool *docker.ClientPool) Engine { return dockerEngine{pool: pool} }

func (e dockerEngine) client(ctx context.Context, envID string) (*client.Client, error) {
	cli, err := e.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("docker connection failed: %w", err)
	}
	return cli, nil
}

func (e dockerEngine) Inspect(ctx context.Context, envID, id string) (container.InspectResponse, error) {
	cli, err := e.client(ctx, envID)
	if err != nil {
		return container.InspectResponse{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return container.InspectResponse{}, fmt.Errorf("inspecting container %s: %w", id, err)
	}
	return res.Container, nil
}

// ImageDefaults returns nil when the image cannot be inspected, which makes the generator copy
// the container's own values instead of subtracting the image's.
func (e dockerEngine) ImageDefaults(ctx context.Context, envID, ref string) *composegen.ImageDefaults {
	cli, err := e.client(ctx, envID)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	img, err := cli.ImageInspect(ctx, ref)
	if err != nil || img.Config == nil {
		return nil
	}
	c := img.Config
	out := &composegen.ImageDefaults{
		Env: c.Env, Labels: c.Labels, Cmd: c.Cmd, Entrypoint: c.Entrypoint, User: c.User,
		WorkingDir: c.WorkingDir, StopSignal: c.StopSignal,
	}
	if c.Healthcheck != nil {
		h := container.HealthConfig(*c.Healthcheck)
		out.Healthcheck = &h
	}
	for p := range c.ExposedPorts {
		out.Exposed = append(out.Exposed, p)
	}
	sort.Strings(out.Exposed)
	return out
}

func (e dockerEngine) Rename(ctx context.Context, envID, id, name string) error {
	cli, err := e.client(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if _, err := cli.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: name}); err != nil {
		return fmt.Errorf("renaming container %s: %w", id, err)
	}
	return nil
}

func (e dockerEngine) Stop(ctx context.Context, envID, id string) error {
	cli, err := e.client(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*docker.CallTimeout)
	defer cancel()
	if _, err := cli.ContainerStop(ctx, id, client.ContainerStopOptions{}); err != nil {
		return fmt.Errorf("stopping container %s: %w", id, err)
	}
	return nil
}

func (e dockerEngine) Start(ctx context.Context, envID, id string) error {
	cli, err := e.client(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if _, err := cli.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("starting container %s: %w", id, err)
	}
	return nil
}

func (e dockerEngine) Remove(ctx context.Context, envID, id string) error {
	cli, err := e.client(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if _, err := cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{}); err != nil {
		return fmt.Errorf("removing container %s: %w", id, err)
	}
	return nil
}
