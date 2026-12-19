// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"path"
	"strconv"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

const (
	dockerTimeout = 30 * time.Second
	pullTimeout   = 5 * time.Minute
	// managedBy marks every container, network and volume this plugin creates; removal only
	// deletes objects carrying it, so a same-named object someone else made is left alone.
	managedBy = "eu.mcharbor.managed-by"
	managedAs = "logging-loki"
)

// Object names. One store per McHarbor and one shipper per environment, so the names are fixed.
const (
	nameLoki         = "mcharbor-loki"
	nameGateway      = "mcharbor-loki-gateway"
	netStore         = "mcharbor-loki-store"
	netEdge          = "mcharbor-loki-edge"
	volLoki          = "mcharbor-loki-data"
	nameAlloy        = "mcharbor-loki-alloy"
	nameSocketProxy  = "mcharbor-loki-socket-proxy"
	netShipInternal  = "mcharbor-loki-ship-internal"
	netShipEgress    = "mcharbor-loki-ship"
	volAlloy         = "mcharbor-loki-alloy-data"
	alloyConfigPath  = "/etc/alloy/mcharbor/config.alloy"
	lokiUID          = 10001
	nginxUID         = 101
	socketProxyPort  = "2375/tcp"
	gatewayPortProto = "3100/tcp"
)

// fileSpec is one file copied into a created container before it starts, so no secret is
// ever in a container's environment or labels.
type fileSpec struct {
	Path string
	Body []byte
	UID  int
	Mode int64
}

// containerSpec is one managed container.
type containerSpec struct {
	Name       string
	Image      string
	Entrypoint []string
	Cmd        []string
	User       string
	Env        []string
	Networks   []string
	Mounts     []mount.Mount
	Files      []fileSpec
	HostPort   int
	ExposePort string
	ReadOnlyFS bool
	// KeepCaps leaves Docker's default capabilities, for the socket proxy whose entrypoint
	// renders its HAProxy configuration as root before it serves.
	KeepCaps bool
}

// engine is the Docker surface the service needs; tests use a fake.
type engine interface {
	// Ensure creates a network or volume once, labelled managed.
	EnsureNetwork(ctx context.Context, envID, name string, internal bool) error
	EnsureVolume(ctx context.Context, envID, name string) error
	// Run replaces a managed container of the same name with spec, writes its files and starts it.
	Run(ctx context.Context, envID string, spec containerSpec) (string, error)
	// WriteFile replaces one file in a managed container.
	WriteFile(ctx context.Context, envID, name string, f fileSpec) error
	// Restart restarts a managed container so it rereads its configuration.
	Restart(ctx context.Context, envID, name string) error
	// Remove deletes managed containers, networks and volumes by name; missing ones are fine.
	Remove(ctx context.Context, envID string, containers, networks, volumes []string) error
}

type dockerPool interface {
	Get(envID string) (any, error)
}

// moby implements engine over the host's per-environment Docker clients, which also reach
// agent environments through the agent transport.
type moby struct{ pool dockerPool }

func (m *moby) client(envID string) (*client.Client, error) {
	if m.pool == nil {
		return nil, fmt.Errorf("%w: no docker pool from the host", ErrDocker)
	}
	raw, err := m.pool.Get(envID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDocker, err)
	}
	cli, ok := raw.(*client.Client)
	if !ok || cli == nil {
		return nil, fmt.Errorf("%w: the host returned %T", ErrDocker, raw)
	}
	return cli, nil
}

func labels() map[string]string { return map[string]string{managedBy: managedAs} }

func (m *moby) EnsureNetwork(ctx context.Context, envID, name string, internal bool) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	res, err := cli.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err == nil {
		if res.Network.Labels[managedBy] != managedAs {
			return fmt.Errorf("%w: network %s exists and is not managed by this plugin", ErrDocker, name)
		}
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("%w: inspecting network %s: %w", ErrDocker, name, err)
	}
	if _, err := cli.NetworkCreate(ctx, name, client.NetworkCreateOptions{Driver: "bridge", Internal: internal, Labels: labels()}); err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("%w: creating network %s: %w", ErrDocker, name, err)
	}
	return nil
}

func (m *moby) EnsureVolume(ctx context.Context, envID, name string) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	if _, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Labels: labels()}); err != nil {
		return fmt.Errorf("%w: creating volume %s: %w", ErrDocker, name, err)
	}
	return nil
}

func (m *moby) pull(ctx context.Context, cli *client.Client, image string) error {
	if _, err := cli.ImageInspect(ctx, image); err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, pullTimeout)
	defer cancel()
	res, err := cli.ImagePull(ctx, image, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("%w: pulling %s: %w", ErrDocker, image, err)
	}
	if err := res.Wait(ctx); err != nil {
		return fmt.Errorf("%w: pulling %s: %w", ErrDocker, image, err)
	}
	return nil
}

// managed reports whether name exists and carries the managed label; a same-named foreign
// container is an error, never a candidate for replacement.
func (m *moby) managed(ctx context.Context, cli *client.Client, name string) (bool, error) {
	res, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: inspecting %s: %w", ErrDocker, name, err)
	}
	if res.Container.Config == nil || res.Container.Config.Labels[managedBy] != managedAs {
		return false, fmt.Errorf("%w: container %s exists and is not managed by this plugin", ErrDocker, name)
	}
	return true, nil
}

func (m *moby) Run(ctx context.Context, envID string, spec containerSpec) (string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return "", err
	}
	if err := m.pull(ctx, cli, spec.Image); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	exists, err := m.managed(ctx, cli, spec.Name)
	if err != nil {
		return "", err
	}
	if exists {
		if _, err := cli.ContainerRemove(ctx, spec.Name, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
			return "", fmt.Errorf("%w: replacing %s: %w", ErrDocker, spec.Name, err)
		}
	}
	host := &container.HostConfig{
		RestartPolicy:  container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
		NetworkMode:    container.NetworkMode(spec.Networks[0]),
		CapDrop:        []string{"ALL"},
		SecurityOpt:    []string{"no-new-privileges:true"},
		Mounts:         spec.Mounts,
		ReadonlyRootfs: spec.ReadOnlyFS,
	}
	if spec.KeepCaps {
		host.CapDrop = nil
	}
	cfg := &container.Config{Image: spec.Image, Labels: labels(), Entrypoint: spec.Entrypoint, Cmd: spec.Cmd, User: spec.User, Env: spec.Env}
	if spec.HostPort > 0 {
		port, err := network.ParsePort(spec.ExposePort)
		if err != nil {
			return "", fmt.Errorf("%w: port %s: %w", ErrInvalidInput, spec.ExposePort, err)
		}
		cfg.ExposedPorts = network.PortSet{port: {}}
		host.PortBindings = network.PortMap{port: {{HostPort: strconv.Itoa(spec.HostPort)}}}
	}
	created, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: spec.Name, Config: cfg, HostConfig: host,
		NetworkingConfig: &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{spec.Networks[0]: {}}},
	})
	if err != nil {
		return "", fmt.Errorf("%w: creating %s: %w", ErrDocker, spec.Name, err)
	}
	discard := func(step string, err error) (string, error) {
		rmCtx, rmCancel := context.WithTimeout(context.Background(), dockerTimeout)
		defer rmCancel()
		if _, rmErr := cli.ContainerRemove(rmCtx, created.ID, client.ContainerRemoveOptions{Force: true}); rmErr != nil {
			return "", fmt.Errorf("%w: %s: %w (and removing the half-made container: %w)", ErrDocker, step, err, rmErr)
		}
		return "", fmt.Errorf("%w: %s: %w", ErrDocker, step, err)
	}
	for _, n := range spec.Networks[1:] {
		if _, err := cli.NetworkConnect(ctx, n, client.NetworkConnectOptions{Container: created.ID}); err != nil {
			return discard("joining "+n, err)
		}
	}
	for _, f := range spec.Files {
		if err := copyFile(ctx, cli, created.ID, f); err != nil {
			return discard("writing "+f.Path, err)
		}
	}
	if _, err := cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		return discard("starting "+spec.Name, err)
	}
	return created.ID, nil
}

func (m *moby) WriteFile(ctx context.Context, envID, name string, f fileSpec) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	exists, err := m.managed(ctx, cli, name)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: container %s does not exist", ErrDocker, name)
	}
	return copyFile(ctx, cli, name, f)
}

func (m *moby) Restart(ctx context.Context, envID, name string) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	if exists, err := m.managed(ctx, cli, name); err != nil || !exists {
		return err
	}
	if _, err := cli.ContainerRestart(ctx, name, client.ContainerRestartOptions{}); err != nil {
		return fmt.Errorf("%w: restarting %s: %w", ErrDocker, name, err)
	}
	return nil
}

func (m *moby) Remove(ctx context.Context, envID string, containers, networks, volumes []string) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	for _, name := range containers {
		exists, err := m.managed(ctx, cli, name)
		if err != nil {
			return err
		}
		if exists {
			if _, err := cli.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
				return fmt.Errorf("%w: removing %s: %w", ErrDocker, name, err)
			}
		}
	}
	for _, name := range networks {
		res, err := cli.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
		if cerrdefs.IsNotFound(err) {
			continue
		}
		if err != nil || res.Network.Labels[managedBy] != managedAs {
			return fmt.Errorf("%w: network %s is not managed by this plugin: %v", ErrDocker, name, err)
		}
		if _, err := cli.NetworkRemove(ctx, name, client.NetworkRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("%w: removing network %s: %w", ErrDocker, name, err)
		}
	}
	for _, name := range volumes {
		res, err := cli.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
		if cerrdefs.IsNotFound(err) {
			continue
		}
		if err != nil || res.Volume.Labels[managedBy] != managedAs {
			return fmt.Errorf("%w: volume %s is not managed by this plugin: %v", ErrDocker, name, err)
		}
		if _, err := cli.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("%w: removing volume %s: %w", ErrDocker, name, err)
		}
	}
	return nil
}

// fileArchive tars one file inside its own directory and returns where to extract it: the
// directory's parent, which the image already has. Only that dedicated directory and the file are
// owned by f.UID (Loki 10001, nginx 101), so a copy never re-owns /etc or an image directory.
func fileArchive(f fileSpec) (*bytes.Buffer, string, error) {
	clean := path.Clean(f.Path)
	dir := path.Dir(clean)
	dest := path.Dir(dir)
	if !path.IsAbs(clean) || dir == "/" || dest == "/" {
		return nil, "", fmt.Errorf("%w: %s must sit in a dedicated directory below a top-level one", ErrInvalidInput, f.Path)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	leaf := path.Base(dir)
	if err := tw.WriteHeader(&tar.Header{Name: leaf + "/", Mode: 0o750, Typeflag: tar.TypeDir, Uid: f.UID, Gid: f.UID}); err != nil {
		return nil, "", err
	}
	if err := tw.WriteHeader(&tar.Header{Name: leaf + "/" + path.Base(clean), Mode: f.Mode, Size: int64(len(f.Body)), Typeflag: tar.TypeReg, Uid: f.UID, Gid: f.UID}); err != nil {
		return nil, "", err
	}
	if _, err := tw.Write(f.Body); err != nil {
		return nil, "", err
	}
	if err := tw.Close(); err != nil {
		return nil, "", err
	}
	return &buf, dest, nil
}

func copyFile(ctx context.Context, cli *client.Client, id string, f fileSpec) error {
	archive, dest, err := fileArchive(f)
	if err != nil {
		return fmt.Errorf("building the archive for %s: %w", f.Path, err)
	}
	if _, err := cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: dest, Content: archive, CopyUIDGID: true}); err != nil {
		return fmt.Errorf("copying %s: %w", f.Path, err)
	}
	return nil
}
