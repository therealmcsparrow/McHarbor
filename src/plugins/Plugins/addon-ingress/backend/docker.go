// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

const (
	controllerImage   = pinnedCaddyImage
	ingressNetwork    = "mcharbor-ingress"
	configVolume      = "mcharbor-ingress-config"
	dataVolume        = "mcharbor-ingress-data"
	autosaveVolume    = "mcharbor-ingress-autosave"
	managedLabel      = "mcharbor.ingress.managed"
	dockerCallTimeout = 30 * time.Second
	pullTimeout       = 5 * time.Minute
	applyTimeout      = 60 * time.Second
	maxLogBytes       = 4096
)

// Apply outcomes, distinguished by the exit code of the apply script.
var (
	ErrConfigRejected = errors.New("ingress: proxy rejected the configuration")
	ErrReloadFailed   = errors.New("ingress: proxy reload failed, previous configuration restored")
	ErrNoController   = errors.New("ingress: controller container not found")
	ErrDockerConn     = errors.New("docker connection failed")
)

// applyScript validates the candidate, keeps the running file as the last good
// one, activates the candidate and rolls back if the reload is refused. Exit 10
// means validation failed (nothing changed); 11 means the reload failed.
const applyScript = `cd /etc/caddy
caddy validate --config Caddyfile.next --adapter caddyfile >apply.log 2>&1 || exit 10
cp -f Caddyfile Caddyfile.good 2>/dev/null
cp -f Caddyfile.next Caddyfile
if ! caddy reload --config Caddyfile --adapter caddyfile >>apply.log 2>&1; then
  cp -f Caddyfile.good Caddyfile 2>/dev/null
  exit 11
fi
`

// engineAPI is the Docker surface the service needs; tests substitute a fake.
type engineAPI interface {
	PublishedPorts(ctx context.Context, envID string) ([]publishedPort, error)
	ContainerIDs(ctx context.Context, envID string) (map[string]string, error)
	Inspect(ctx context.Context, envID string) (*controllerState, error)
	Install(ctx context.Context, envID, image, caddyfile string) error
	Remove(ctx context.Context, envID string, purgeCerts bool) error
	Apply(ctx context.Context, envID, caddyfile string) error
	ConnectTargets(ctx context.Context, envID string, targets []string) map[string]error
	Certs(ctx context.Context, envID string) (map[string]CertInfo, error)
}

// controllerState is the live view of the managed container.
type controllerState struct {
	Running   bool
	State     string
	Image     string
	StartedAt string
}

// dockerPool is the slice of the host's client pool this plugin uses.
type dockerPool interface {
	Get(envID string) (any, error)
}

// moby implements engineAPI over the host's per-environment Docker clients,
// which reach agent environments through the agent transport.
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

func (m *moby) PublishedPorts(ctx context.Context, envID string) ([]publishedPort, error) {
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
	var out []publishedPort
	for _, c := range res.Items {
		name := ""
		if len(c.Names) > 0 {
			name = c.Names[0]
			if len(name) > 0 && name[0] == '/' {
				name = name[1:]
			}
		}
		for _, p := range c.Ports {
			if p.PublicPort != 0 && p.Type == "tcp" {
				out = append(out, publishedPort{Container: name, Port: int(p.PublicPort)})
			}
		}
	}
	return out, nil
}

// ContainerIDs maps every container name of the environment, stopped ones included, to its id. A route
// stores a name, and the host launcher groups a link under the container id it is given.
func (m *moby) ContainerIDs(ctx context.Context, envID string) (map[string]string, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true, Limit: 1000})
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	out := make(map[string]string, len(res.Items))
	for _, c := range res.Items {
		for _, name := range c.Names {
			out[strings.TrimPrefix(name, "/")] = c.ID
		}
	}
	return out, nil
}

func (m *moby) Inspect(ctx context.Context, envID string) (*controllerState, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(ctx, controllerContainer, client.ContainerInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("inspecting controller: %w", err)
	}
	st := &controllerState{}
	if res.Container.State != nil {
		st.Running = res.Container.State.Running
		st.State = string(res.Container.State.Status)
		st.StartedAt = res.Container.State.StartedAt
	}
	if res.Container.Config != nil {
		st.Image = res.Container.Config.Image
	}
	return st, nil
}

func (m *moby) ensureNetwork(ctx context.Context, cli *client.Client) error {
	if _, err := cli.NetworkInspect(ctx, ingressNetwork, client.NetworkInspectOptions{}); err == nil {
		return nil
	} else if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("inspecting network: %w", err)
	}
	_, err := cli.NetworkCreate(ctx, ingressNetwork, client.NetworkCreateOptions{
		Driver: "bridge", Labels: map[string]string{managedLabel: "true"},
	})
	if err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("creating network: %w", err)
	}
	return nil
}

func (m *moby) Install(ctx context.Context, envID, image, caddyfile string) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	netCtx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	if err := m.ensureNetwork(netCtx, cli); err != nil {
		return err
	}
	if _, err := cli.ImageInspect(netCtx, image); err != nil {
		pullCtx, pullCancel := context.WithTimeout(ctx, pullTimeout)
		defer pullCancel()
		pull, pErr := cli.ImagePull(pullCtx, image, client.ImagePullOptions{})
		if pErr != nil {
			return fmt.Errorf("pulling %s: %w", image, pErr)
		}
		if wErr := pull.Wait(pullCtx); wErr != nil {
			return fmt.Errorf("pulling %s: %w", image, wErr)
		}
	}

	createCtx, createCancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer createCancel()
	created, err := cli.ContainerCreate(createCtx, client.ContainerCreateOptions{
		Name: controllerContainer,
		Config: &container.Config{
			Image:  image,
			Labels: map[string]string{managedLabel: "true"},
			ExposedPorts: network.PortSet{
				network.MustParsePort("80/tcp"):  {},
				network.MustParsePort("443/tcp"): {},
				network.MustParsePort("443/udp"): {},
			},
		},
		HostConfig: &container.HostConfig{
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			PortBindings: network.PortMap{
				network.MustParsePort("80/tcp"):  {{HostPort: "80"}},
				network.MustParsePort("443/tcp"): {{HostPort: "443"}},
				network.MustParsePort("443/udp"): {{HostPort: "443"}},
			},
			Mounts: []mount.Mount{
				{Type: mount.TypeVolume, Source: configVolume, Target: "/etc/caddy"},
				{Type: mount.TypeVolume, Source: dataVolume, Target: "/data"},
				{Type: mount.TypeVolume, Source: autosaveVolume, Target: "/config"},
			},
		},
		NetworkingConfig: &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{ingressNetwork: {}},
		},
	})
	if err != nil {
		return fmt.Errorf("creating controller: %w", err)
	}
	if err := copyFile(createCtx, cli, created.ID, "Caddyfile", caddyfile); err != nil {
		m.discard(cli, created.ID)
		return err
	}
	if _, err := cli.ContainerStart(createCtx, created.ID, client.ContainerStartOptions{}); err != nil {
		m.discard(cli, created.ID)
		return fmt.Errorf("starting controller: %w", err)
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

func (m *moby) Remove(ctx context.Context, envID string, purgeCerts bool) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	if _, err := cli.ContainerRemove(ctx, controllerContainer, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("removing controller: %w", err)
	}
	volumes := []string{configVolume, autosaveVolume}
	if purgeCerts {
		volumes = append(volumes, dataVolume)
	}
	for _, v := range volumes {
		if _, err := cli.VolumeRemove(ctx, v, client.VolumeRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("removing volume %s: %w", v, err)
		}
	}
	return nil
}

func tarOf(name, body string) (io.Reader, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		return nil, err
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return &buf, nil
}

func copyFile(ctx context.Context, cli *client.Client, id, name, body string) error {
	archive, err := tarOf(name, body)
	if err != nil {
		return fmt.Errorf("building config archive: %w", err)
	}
	if _, err := cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/etc/caddy", Content: archive}); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}
	return nil
}

// Apply writes the candidate config, then validates and reloads it inside the
// container. Detached exec is used because attached exec bypasses the agent
// transport; the exit code is polled and the log is read back from a file.
func (m *moby) Apply(ctx context.Context, envID, caddyfile string) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, applyTimeout)
	defer cancel()
	if err := copyFile(ctx, cli, controllerContainer, "Caddyfile.next", caddyfile); err != nil {
		if cerrdefs.IsNotFound(err) {
			return ErrNoController
		}
		return err
	}
	ex, err := cli.ExecCreate(ctx, controllerContainer, client.ExecCreateOptions{Cmd: []string{"sh", "-c", applyScript}})
	if err != nil {
		return fmt.Errorf("creating apply exec: %w", err)
	}
	if _, err := cli.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return fmt.Errorf("starting apply exec: %w", err)
	}
	code, err := waitExec(ctx, cli, ex.ID)
	if err != nil {
		return err
	}
	switch code {
	case 0:
		return nil
	case 10:
		return fmt.Errorf("%w: %s", ErrConfigRejected, m.readLog(ctx, cli))
	case 11:
		return fmt.Errorf("%w: %s", ErrReloadFailed, m.readLog(ctx, cli))
	default:
		return fmt.Errorf("apply exec exited with status %d: %s", code, m.readLog(ctx, cli))
	}
}

// pruneWakeScript deletes every wake token file whose name is not among the arguments.
const pruneWakeScript = `cd /etc/caddy/wake 2>/dev/null || exit 0
for f in *; do
  keep=0
  for k in "$@"; do [ "$f" = "$k" ] && keep=1; done
  [ "$keep" = 1 ] || rm -f -- "$f"
done
`

// WriteWakeFiles writes one 0600 token file per parked route under /etc/caddy/wake and removes the rest.
func (m *moby) WriteWakeFiles(ctx context.Context, envID string, files map[string]string) error {
	cli, err := m.client(envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, applyTimeout)
	defer cancel()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	names := make([]string, 0, len(files))
	if err := tw.WriteHeader(&tar.Header{Name: "wake/", Mode: 0o700, Typeflag: tar.TypeDir}); err != nil {
		return fmt.Errorf("building wake archive: %w", err)
	}
	for name, token := range files {
		names = append(names, name)
		if err := tw.WriteHeader(&tar.Header{Name: "wake/" + name, Mode: 0o600, Size: int64(len(token)), Typeflag: tar.TypeReg}); err != nil {
			return fmt.Errorf("building wake archive: %w", err)
		}
		if _, err := tw.Write([]byte(token)); err != nil {
			return fmt.Errorf("building wake archive: %w", err)
		}
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("building wake archive: %w", err)
	}
	if _, err := cli.CopyToContainer(ctx, controllerContainer, client.CopyToContainerOptions{DestinationPath: "/etc/caddy", Content: &buf}); err != nil {
		if cerrdefs.IsNotFound(err) {
			return ErrNoController
		}
		return fmt.Errorf("writing wake tokens: %w", err)
	}
	ex, err := cli.ExecCreate(ctx, controllerContainer, client.ExecCreateOptions{Cmd: append([]string{"sh", "-c", pruneWakeScript, "sh"}, names...)})
	if err != nil {
		return fmt.Errorf("creating wake prune exec: %w", err)
	}
	if _, err := cli.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return fmt.Errorf("starting wake prune exec: %w", err)
	}
	if code, err := waitExec(ctx, cli, ex.ID); err != nil {
		return err
	} else if code != 0 {
		return fmt.Errorf("wake prune exec exited with status %d", code)
	}
	return nil
}

func waitExec(ctx context.Context, cli *client.Client, id string) (int, error) {
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	for {
		res, err := cli.ExecInspect(ctx, id, client.ExecInspectOptions{})
		if err != nil {
			return 0, fmt.Errorf("inspecting apply exec: %w", err)
		}
		if !res.Running {
			return res.ExitCode, nil
		}
		select {
		case <-ctx.Done():
			return 0, fmt.Errorf("waiting for apply exec: %w", ctx.Err())
		case <-t.C:
		}
	}
}

func (m *moby) readLog(ctx context.Context, cli *client.Client) string {
	res, err := cli.CopyFromContainer(ctx, controllerContainer, client.CopyFromContainerOptions{SourcePath: "/etc/caddy/apply.log"})
	if err != nil {
		return "(no log)"
	}
	defer closeQuietly(res.Content)
	tr := tar.NewReader(res.Content)
	if _, err := tr.Next(); err != nil {
		return "(no log)"
	}
	raw, err := io.ReadAll(io.LimitReader(tr, maxLogBytes))
	if err != nil {
		return "(no log)"
	}
	return string(raw)
}

// ConnectTargets joins each target container to the ingress network so Caddy
// can resolve it by name. A target that does not exist is reported, not fatal.
func (m *moby) ConnectTargets(ctx context.Context, envID string, targets []string) map[string]error {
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
			if _, ok := res.Container.NetworkSettings.Networks[ingressNetwork]; ok {
				continue
			}
		}
		if _, err := cli.NetworkConnect(ctx, ingressNetwork, client.NetworkConnectOptions{Container: t}); err != nil && !cerrdefs.IsConflict(err) {
			out[t] = fmt.Errorf("connecting target %s: %w", t, err)
		}
	}
	return out
}

func (m *moby) Certs(ctx context.Context, envID string) (map[string]CertInfo, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.CopyFromContainer(ctx, controllerContainer, client.CopyFromContainerOptions{SourcePath: "/data/caddy/certificates"})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return map[string]CertInfo{}, nil
		}
		return nil, fmt.Errorf("reading certificates: %w", err)
	}
	defer closeQuietly(res.Content)
	return ParseCertArchive(res.Content, time.Now())
}
