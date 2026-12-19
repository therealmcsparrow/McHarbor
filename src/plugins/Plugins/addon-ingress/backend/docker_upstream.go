// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// maxMetricsBytes bounds how much of the proxy's metrics text is read back.
const maxMetricsBytes = 4 << 20

// metricsScript fetches the admin endpoint from inside the controller and keeps the text in a file,
// because a detached exec has no stdout to read; exit 0 means the file is complete.
const metricsScript = `wget -q -T 10 -O /etc/caddy/metrics.txt http://localhost:2019/metrics`

var (
	_ metricsEngine  = (*moby)(nil)
	_ upstreamEngine = (*moby)(nil)
	_ projectEngine  = (*moby)(nil)
)

// ContainerProjects maps every container name of the environment that compose started, stopped ones
// included, to its compose project.
func (m *moby) ContainerProjects(ctx context.Context, envID string) (map[string]string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true, Limit: 1000,
		Filters: make(client.Filters).Add("label", "com.docker.compose.project")})
	if err != nil {
		return nil, fmt.Errorf("listing compose containers: %w", err)
	}
	out := make(map[string]string, len(res.Items))
	for _, c := range res.Items {
		project := c.Labels["com.docker.compose.project"]
		for _, name := range c.Names {
			out[strings.TrimPrefix(name, "/")] = project
		}
	}
	return out, nil
}

// RawMetrics reads the controller's Prometheus text through a detached exec, like Apply, so it
// also works on agent environments.
func (m *moby) RawMetrics(ctx context.Context, envID string) (string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, applyTimeout)
	defer cancel()
	ex, err := cli.ExecCreate(ctx, controllerContainer, client.ExecCreateOptions{Cmd: []string{"sh", "-c", metricsScript}})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return "", ErrNoController
		}
		return "", fmt.Errorf("creating metrics exec: %w", err)
	}
	if _, err := cli.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return "", fmt.Errorf("starting metrics exec: %w", err)
	}
	code, err := waitExec(ctx, cli, ex.ID)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("reading proxy metrics: exec exited with status %d", code)
	}
	res, err := cli.CopyFromContainer(ctx, controllerContainer, client.CopyFromContainerOptions{SourcePath: "/etc/caddy/metrics.txt"})
	if err != nil {
		return "", fmt.Errorf("copying proxy metrics: %w", err)
	}
	defer closeQuietly(res.Content)
	tr := tar.NewReader(res.Content)
	if _, err := tr.Next(); err != nil {
		return "", fmt.Errorf("reading proxy metrics archive: %w", err)
	}
	raw, err := io.ReadAll(io.LimitReader(tr, maxMetricsBytes))
	if err != nil {
		return "", fmt.Errorf("reading proxy metrics: %w", err)
	}
	return string(raw), nil
}

// Replicas lists the names of the running containers compose started for the service.
func (m *moby) Replicas(ctx context.Context, envID, project, service string) ([]string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{
		Limit: 1000,
		Filters: make(client.Filters).
			Add("label", "com.docker.compose.project="+project).
			Add("label", "com.docker.compose.service="+service),
	})
	if err != nil {
		return nil, fmt.Errorf("listing replicas: %w", err)
	}
	names := make([]string, 0, len(res.Items))
	for _, c := range res.Items {
		if len(c.Names) > 0 {
			names = append(names, strings.TrimPrefix(c.Names[0], "/"))
		}
	}
	slices.Sort(names)
	return names, nil
}

// SyncReplicas joins every running container of the compose service to the ingress network with
// alias, replacing an earlier attachment that lacks it, and returns the replicas' names.
func (m *moby) SyncReplicas(ctx context.Context, envID, project, service, alias string) ([]string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{
		Limit: 1000,
		Filters: make(client.Filters).
			Add("label", "com.docker.compose.project="+project).
			Add("label", "com.docker.compose.service="+service),
	})
	if err != nil {
		return nil, fmt.Errorf("listing replicas: %w", err)
	}
	names := make([]string, 0, len(res.Items))
	for _, c := range res.Items {
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		names = append(names, name)
		if err := m.attachAlias(ctx, cli, c.ID, alias); err != nil {
			return nil, fmt.Errorf("attaching replica %s: %w", name, err)
		}
	}
	slices.Sort(names)
	return names, nil
}

func (m *moby) attachAlias(ctx context.Context, cli *client.Client, id, alias string) error {
	if err := m.ensureNetwork(ctx, cli); err != nil {
		return err
	}
	insp, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspecting replica: %w", err)
	}
	if insp.Container.NetworkSettings != nil {
		if ep, ok := insp.Container.NetworkSettings.Networks[ingressNetwork]; ok && ep != nil {
			if slices.Contains(ep.Aliases, alias) {
				return nil
			}
			if _, err := cli.NetworkDisconnect(ctx, ingressNetwork, client.NetworkDisconnectOptions{Container: id}); err != nil && !cerrdefs.IsNotFound(err) {
				return fmt.Errorf("detaching replica from the ingress network: %w", err)
			}
		}
	}
	_, err = cli.NetworkConnect(ctx, ingressNetwork, client.NetworkConnectOptions{
		Container:      id,
		EndpointConfig: &network.EndpointSettings{Aliases: []string{alias}},
	})
	if err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("joining the ingress network: %w", err)
	}
	return nil
}
