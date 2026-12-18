// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

const (
	dockerCallTimeout = 30 * time.Second
	pullTimeout       = 5 * time.Minute
)

// ErrNotManaged is an object that exists under a plugin-owned name but does not carry the managed
// label. It belongs to someone else and is never removed.
var ErrNotManaged = errors.New("tunnel: object exists but is not managed by this plugin")

// managedContainer is a connector found by label.
type managedContainer struct {
	ID     string
	Name   string
	Labels map[string]string
}

// engineAPI is the Docker surface the service needs; tests substitute a fake.
type engineAPI interface {
	// Deploy creates the networks, volumes and container of spec, writes its files and starts it.
	Deploy(ctx context.Context, envID string, spec ContainerSpec) error
	// State returns the container's state, or "" when it does not exist.
	State(ctx context.Context, envID, name string) (string, error)
	// PutFile replaces one file inside a running connector.
	PutFile(ctx context.Context, envID, name string, f FileSpec) error
	// Containers lists the running containers of the environment, for target resolution.
	Containers(ctx context.Context, envID string) ([]containerInfo, error)
	// Connect joins each target container to network; a missing target is reported, not fatal.
	Connect(ctx context.Context, envID, network string, targets []string) map[string]error
	// Remove deletes the connector and the network and volume the tunnel owns, each only if labelled managed.
	Remove(ctx context.Context, envID string, t Tunnel) error
	// Managed lists every container carrying the managed label.
	Managed(ctx context.Context, envID string) ([]managedContainer, error)
}

// dockerPool is the slice of the host's client pool this plugin uses.
type dockerPool interface {
	Get(envID string) (any, error)
}

// moby implements engineAPI over the host's per-environment Docker clients, which reach agent
// environments through the agent transport.
type moby struct{ pool dockerPool }

func (m *moby) client(envID string) (*client.Client, error) {
	if m.pool == nil {
		return nil, fmt.Errorf("%w: no docker pool from host", ErrDockerConn)
	}
	raw, err := m.pool.Get(envID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDockerConn, err)
	}
	cli, ok := raw.(*client.Client)
	if !ok || cli == nil {
		return nil, fmt.Errorf("%w: host returned %T, not a docker client", ErrDockerConn, raw)
	}
	return cli, nil
}

func managedLabels(extra map[string]string) map[string]string {
	out := map[string]string{managedLabel: "true"}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func (m *moby) ensureNetwork(ctx context.Context, cli *client.Client, name string, labels map[string]string) error {
	if _, err := cli.NetworkInspect(ctx, name, client.NetworkInspectOptions{}); err == nil {
		return nil
	} else if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("inspecting network %s: %w", name, err)
	}
	_, err := cli.NetworkCreate(ctx, name, client.NetworkCreateOptions{Driver: "bridge", Labels: managedLabels(labels)})
	if err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("creating network %s: %w", name, err)
	}
	return nil
}

func (m *moby) pullIfMissing(ctx context.Context, cli *client.Client, image string) error {
	if _, err := cli.ImageInspect(ctx, image); err == nil {
		return nil
	}
	pullCtx, cancel := context.WithTimeout(ctx, pullTimeout)
	defer cancel()
	pull, err := cli.ImagePull(pullCtx, image, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pulling %s: %w", image, err)
	}
	if err := pull.Wait(pullCtx); err != nil {
		return fmt.Errorf("pulling %s: %w", image, err)
	}
	return nil
}

// Deploy builds the container from spec. The token file is copied in before the first start, so the
// secret never appears in the container's environment or configuration.
func (m *moby) Deploy(ctx context.Context, envID string, spec ContainerSpec) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	if err := m.pullIfMissing(ctx, cli, spec.Image); err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	id := spec.Labels[tunnelIDLabel]
	for _, n := range spec.ManagedNetworks {
		if err := m.ensureNetwork(callCtx, cli, n, map[string]string{tunnelIDLabel: id}); err != nil {
			return err
		}
	}
	if !validNetworkName(spec.Network) {
		return fmt.Errorf("%w: connectors may not join the %s network", ErrInvalidConfig, spec.Network)
	}
	joined, err := cli.NetworkInspect(callCtx, spec.Network, client.NetworkInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return fmt.Errorf("%w: network %s does not exist", ErrInvalidConfig, spec.Network)
		}
		return fmt.Errorf("inspecting network %s: %w", spec.Network, err)
	}
	if spec.StackProject != "" && !networkBelongsToProject(joined.Network.Labels, spec.StackProject) {
		return fmt.Errorf("%w: network %s does not belong to stack %s", ErrInvalidConfig, spec.Network, spec.StackProject)
	}
	mounts := make([]mount.Mount, 0, len(spec.Volumes))
	for vol, target := range spec.Volumes {
		if _, err := cli.VolumeCreate(callCtx, client.VolumeCreateOptions{Name: vol, Labels: managedLabels(map[string]string{tunnelIDLabel: id})}); err != nil {
			return fmt.Errorf("creating volume %s: %w", vol, err)
		}
		mounts = append(mounts, mount.Mount{Type: mount.TypeVolume, Source: vol, Target: target})
	}
	endpoints := map[string]*network.EndpointSettings{spec.Network: {}}
	created, err := cli.ContainerCreate(callCtx, client.ContainerCreateOptions{
		Name: spec.Name,
		Config: &container.Config{
			Image: spec.Image, Labels: spec.Labels, Env: spec.Env, Cmd: spec.Cmd, User: spec.User,
		},
		HostConfig: &container.HostConfig{
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			NetworkMode:   container.NetworkMode(spec.Network),
			CapDrop:       []string{"ALL"},
			SecurityOpt:   []string{"no-new-privileges:true"},
			Mounts:        mounts,
		},
		NetworkingConfig: &network.NetworkingConfig{EndpointsConfig: endpoints},
	})
	if err != nil {
		return fmt.Errorf("creating connector: %w", err)
	}
	fail := func(step string, err error) error {
		m.discard(cli, created.ID)
		return fmt.Errorf("%s: %w", step, err)
	}
	for _, f := range spec.Files {
		if err := putFile(callCtx, cli, created.ID, f); err != nil {
			return fail("writing "+f.Path, err)
		}
	}
	if _, err := cli.ContainerStart(callCtx, created.ID, client.ContainerStartOptions{}); err != nil {
		return fail("starting connector", err)
	}
	return nil
}

func (m *moby) discard(cli *client.Client, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerCallTimeout)
	defer cancel()
	if _, err := cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true}); err != nil {
		return
	}
}

// tarOfFile archives one file with its parent directories, owned by f.UID, so it lands with the right owner.
func tarOfFile(f FileSpec) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	rel := strings.TrimPrefix(f.Path, "/")
	dir := ""
	for _, part := range strings.Split(path.Dir(rel), "/") {
		if part == "." || part == "" {
			continue
		}
		dir = path.Join(dir, part)
		if err := tw.WriteHeader(&tar.Header{Name: dir + "/", Mode: 0o755, Typeflag: tar.TypeDir, Uid: f.UID, Gid: f.UID}); err != nil {
			return nil, err
		}
	}
	if err := tw.WriteHeader(&tar.Header{Name: rel, Mode: f.Mode, Size: int64(len(f.Body)), Typeflag: tar.TypeReg, Uid: f.UID, Gid: f.UID}); err != nil {
		return nil, err
	}
	if _, err := tw.Write(f.Body); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return &buf, nil
}

func putFile(ctx context.Context, cli *client.Client, id string, f FileSpec) error {
	archive, err := tarOfFile(f)
	if err != nil {
		return fmt.Errorf("building archive: %w", err)
	}
	_, err = cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/", Content: archive, CopyUIDGID: true})
	return err
}

func (m *moby) State(ctx context.Context, envID, name string) (string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("inspecting connector: %w", err)
	}
	if res.Container.State == nil {
		return "unknown", nil
	}
	return string(res.Container.State.Status), nil
}

func (m *moby) PutFile(ctx context.Context, envID, name string, f FileSpec) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	if err := m.requireManaged(ctx, cli, name); err != nil {
		return err
	}
	return putFile(ctx, cli, name, f)
}

// requireManaged refuses a container that exists without the managed label.
func (m *moby) requireManaged(ctx context.Context, cli *client.Client, name string) error {
	res, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		return err
	}
	if res.Container.Config == nil || res.Container.Config.Labels[managedLabel] != "true" {
		return fmt.Errorf("%w: container %s", ErrNotManaged, name)
	}
	return nil
}

func (m *moby) Connect(ctx context.Context, envID, netName string, targets []string) map[string]error {
	out := map[string]error{}
	cli, err := m.client(envID)
	if err != nil {
		for _, t := range targets {
			out[t] = err
		}
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	for _, t := range targets {
		res, err := cli.ContainerInspect(ctx, t, client.ContainerInspectOptions{})
		if err != nil {
			out[t] = fmt.Errorf("inspecting target %s: %w", t, err)
			continue
		}
		if res.Container.NetworkSettings != nil {
			if _, ok := res.Container.NetworkSettings.Networks[netName]; ok {
				continue
			}
		}
		if _, err := cli.NetworkConnect(ctx, netName, client.NetworkConnectOptions{Container: t}); err != nil && !cerrdefs.IsConflict(err) {
			out[t] = fmt.Errorf("connecting target %s: %w", t, err)
		}
	}
	return out
}

// Remove deletes what the tunnel owns. Each object is looked up and deleted only when it carries the
// managed label: a container, network or volume that merely shares the name is reported and left alone.
func (m *moby) Remove(ctx context.Context, envID string, t Tunnel) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	if err := m.requireManaged(ctx, cli, t.containerName()); err == nil {
		if _, err := cli.ContainerRemove(ctx, t.containerName(), client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("removing connector: %w", err)
		}
	} else if !cerrdefs.IsNotFound(err) {
		return err
	}
	if err := m.removeNetwork(ctx, cli, t.networkName()); err != nil {
		return err
	}
	vol, err := cli.VolumeInspect(ctx, t.stateVolume(), client.VolumeInspectOptions{})
	switch {
	case err == nil && vol.Volume.Labels[managedLabel] == "true":
		if _, err := cli.VolumeRemove(ctx, t.stateVolume(), client.VolumeRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("removing volume: %w", err)
		}
	case err == nil:
		return fmt.Errorf("%w: volume %s", ErrNotManaged, t.stateVolume())
	case !cerrdefs.IsNotFound(err):
		return fmt.Errorf("inspecting volume: %w", err)
	}
	return nil
}

// removeNetwork disconnects the targets an exposure joined, then deletes the network if it is ours.
func (m *moby) removeNetwork(ctx context.Context, cli *client.Client, name string) error {
	res, err := cli.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("inspecting network: %w", err)
	}
	if res.Network.Labels[managedLabel] != "true" {
		return fmt.Errorf("%w: network %s", ErrNotManaged, name)
	}
	for id := range res.Network.Containers {
		if _, err := cli.NetworkDisconnect(ctx, name, client.NetworkDisconnectOptions{Container: id, Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("disconnecting %s: %w", id, err)
		}
	}
	if _, err := cli.NetworkRemove(ctx, name, client.NetworkRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("removing network: %w", err)
	}
	return nil
}

func (m *moby) Containers(ctx context.Context, envID string) ([]containerInfo, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{All: false, Limit: 1000})
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	out := make([]containerInfo, 0, len(res.Items))
	for _, c := range res.Items {
		info := containerInfo{Names: c.Names, Labels: c.Labels}
		if c.NetworkSettings != nil {
			for name := range c.NetworkSettings.Networks {
				info.Networks = append(info.Networks, name)
			}
		}
		seen := map[int]bool{}
		for _, p := range c.Ports {
			if p.Type == "tcp" && !seen[int(p.PrivatePort)] {
				seen[int(p.PrivatePort)] = true
				info.Ports = append(info.Ports, int(p.PrivatePort))
			}
		}
		slices.Sort(info.Ports)
		if c.Labels[composeServiceLabel] != "" {
			info.Aliases = m.aliasesOf(ctx, cli, c.ID)
		}
		out = append(out, info)
	}
	return out, nil
}

// aliasesOf reads the names Docker reports for a container on each of its networks (network aliases and
// DNS names) from an inspect. The container list does not carry them reliably. A failed inspect yields no
// aliases, so the container is dialled by its own name.
func (m *moby) aliasesOf(ctx context.Context, cli *client.Client, id string) map[string][]string {
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil || res.Container.NetworkSettings == nil {
		return nil
	}
	out := map[string][]string{}
	for name, ep := range res.Container.NetworkSettings.Networks {
		if ep == nil {
			continue
		}
		names := append(slices.Clone(ep.Aliases), ep.DNSNames...)
		slices.Sort(names)
		out[name] = slices.Compact(names)
	}
	return out
}

func (m *moby) Managed(ctx context.Context, envID string) ([]managedContainer, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{
		All: true, Limit: 1000, Filters: make(client.Filters).Add("label", managedLabel+"=true"),
	})
	if err != nil {
		return nil, fmt.Errorf("listing connectors: %w", err)
	}
	out := make([]managedContainer, 0, len(res.Items))
	for _, c := range res.Items {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, managedContainer{ID: c.ID, Name: name, Labels: c.Labels})
	}
	return out, nil
}
