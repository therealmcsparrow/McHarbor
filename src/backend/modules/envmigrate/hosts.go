// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strconv"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// MigrationLabel marks every volume a migration created on the target, with the migration id as its
// value; a resumed run empties only these, and cleanup finds them by it.
const MigrationLabel = "com.mcharbor.migration"

// composeProjectLabel and composeServiceLabel are Docker Compose's own labels.
const (
	composeProjectLabel = "com.docker.compose.project"
	composeNetworkLabel = "com.docker.compose.network"
	swarmNamespaceLabel = "com.docker.stack.namespace"
	swarmServiceLabel   = "com.docker.swarm.service.id"
)

// helperPurpose labels the helpers this module runs (emptiness checks, the probe fill).
const helperPurpose = "env-migrate"

// MountInfo is one mount of a container: a named volume or a host bind.
type MountInfo struct {
	Type        string
	Name        string
	Source      string
	Destination string
}

// ContainerInfo is what a plan and a verification read of one container.
type ContainerInfo struct {
	ID         string
	Name       string
	Image      string
	Project    string
	Labels     map[string]string
	Running    bool
	Health     string
	Ports      []string
	Mounts     []MountInfo
	Networks   []string
	HasDevices bool
}

// VolumeInfo is one Docker volume; HasOptions is true when it carries driver options.
type VolumeInfo struct {
	Name       string
	Driver     string
	Labels     map[string]string
	HasOptions bool
}

// ImageInfo is one image on a host; Present is false when the host does not have it.
type ImageInfo struct {
	Ref       string
	Present   bool
	LocalOnly bool
	Arch      string
}

// HostInventory is one environment's containers, volumes and networks.
type HostInventory struct {
	Arch       string
	Containers []ContainerInfo
	Volumes    map[string]VolumeInfo
	// Networks maps each network name to the compose project that created it ("" for none).
	Networks map[string]string
}

// Hosts is the Docker work a migration does outside the copy contract: inventories, volumes,
// images and the containers the commit removes. The Docker client pool implements it; tests fake it.
type Hosts interface {
	Inventory(ctx context.Context, envID string) (HostInventory, error)
	Image(ctx context.Context, envID, ref string) (ImageInfo, error)
	PullImage(ctx context.Context, envID, ref string) error
	// VolumeState reports whether the volume exists, whether it is empty and its migration label.
	VolumeState(ctx context.Context, envID, name string) (exists, empty bool, label string, err error)
	// FolderEmpty reports whether a host folder is missing or empty.
	FolderEmpty(ctx context.Context, envID, path string) (bool, error)
	CreateVolume(ctx context.Context, envID string, like VolumeInfo, migrationID string) error
	EmptyVolume(ctx context.Context, envID, name string) error
	RemoveVolume(ctx context.Context, envID, name string) error
	FillVolume(ctx context.Context, envID, name string, mib int) error
	StartContainer(ctx context.Context, envID, id string) error
	RemoveContainer(ctx context.Context, envID, id string) error
	// DisableRestart sets the restart policy of each container to "no" and returns the policies it
	// replaced, so a reboot of the old host never starts a copy that already moved.
	DisableRestart(ctx context.Context, envID string, ids []string) (map[string]RestartPolicy, error)
	// RestoreRestart puts recorded restart policies back (a rollback before the old copy starts).
	RestoreRestart(ctx context.Context, envID string, policies map[string]RestartPolicy) error
	// Symlinked reports whether any part of path below its top-level folder is a symbolic link, which
	// a copy refuses because the link could lead the copy outside the folder the operator ticked.
	Symlinked(ctx context.Context, envID, path string) (bool, error)
	// ResolveTop follows the chain of links at path's top-level folder on the host, up to maxLinkHops,
	// and returns every place the path lands on the way (/data/x where /data -> /mnt -> /etc gives
	// /mnt/x and /etc/x), so no hop of a chain can hide a system path. A longer chain is an error.
	ResolveTop(ctx context.Context, envID, path string) ([]string, error)
}

// RestartPolicy is one container's restart policy as Docker reports it.
type RestartPolicy struct {
	Name     string `json:"name"`
	MaxRetry int    `json:"maxRetry,omitempty"`
}

// dockerHosts is Hosts over the Docker client pool.
type dockerHosts struct{ pool *docker.ClientPool }

func (h dockerHosts) cli(ctx context.Context, envID string) (*client.Client, error) {
	if h.pool == nil {
		return nil, errors.New("no Docker client pool")
	}
	c, err := h.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("docker connection failed: %w", err)
	}
	return c, nil
}

// normalizeArch maps the daemon's uname spelling to the image platform spelling.
func normalizeArch(a string) string {
	switch strings.ToLower(a) {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	case "armv7l", "arm":
		return "arm"
	}
	return strings.ToLower(a)
}

// Inventory reads containers (inspected for devices and mounts), volumes, networks and the architecture.
func (h dockerHosts) Inventory(ctx context.Context, envID string) (HostInventory, error) {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return HostInventory{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*docker.CallTimeout)
	defer cancel()
	inv := HostInventory{Volumes: map[string]VolumeInfo{}, Networks: map[string]string{}}
	info, err := cli.Info(ctx, client.InfoOptions{})
	if err != nil {
		return HostInventory{}, fmt.Errorf("reading the Docker host: %w", err)
	}
	inv.Arch = normalizeArch(info.Info.Architecture)
	list, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return HostInventory{}, fmt.Errorf("listing containers: %w", err)
	}
	// bounded by the containers on one host
	for _, c := range list.Items {
		ci := ContainerInfo{ID: c.ID, Image: c.Image, Labels: c.Labels, Project: c.Labels[composeProjectLabel],
			Running: c.State == container.StateRunning}
		if len(c.Names) > 0 {
			ci.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		if c.Health != nil {
			ci.Health = string(c.Health.Status)
		}
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				ci.Ports = append(ci.Ports, strconv.Itoa(int(p.PublicPort))+"/"+p.Type)
			}
		}
		for _, m := range c.Mounts {
			ci.Mounts = append(ci.Mounts, MountInfo{Type: string(m.Type), Name: m.Name, Source: m.Source, Destination: m.Destination})
		}
		if c.NetworkSettings != nil {
			for name := range c.NetworkSettings.Networks {
				ci.Networks = append(ci.Networks, name)
			}
		}
		if ins, err := cli.ContainerInspect(ctx, c.ID, client.ContainerInspectOptions{}); err == nil && ins.Container.HostConfig != nil {
			ci.HasDevices = len(ins.Container.HostConfig.Devices) > 0
		}
		inv.Containers = append(inv.Containers, ci)
	}
	vols, err := cli.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return HostInventory{}, fmt.Errorf("listing volumes: %w", err)
	}
	for _, v := range vols.Items {
		inv.Volumes[v.Name] = VolumeInfo{Name: v.Name, Driver: v.Driver, Labels: v.Labels, HasOptions: len(v.Options) > 0}
	}
	nets, err := cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return HostInventory{}, fmt.Errorf("listing networks: %w", err)
	}
	for _, n := range nets.Items {
		inv.Networks[n.Name] = n.Labels[composeProjectLabel]
	}
	return inv, nil
}

// Image inspects ref; a missing image is Present false, not an error.
func (h dockerHosts) Image(ctx context.Context, envID, ref string) (ImageInfo, error) {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return ImageInfo{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	res, err := cli.ImageInspect(ctx, ref)
	if cerrdefs.IsNotFound(err) {
		return ImageInfo{Ref: ref}, nil
	}
	if err != nil {
		return ImageInfo{}, fmt.Errorf("inspecting image %s: %w", ref, err)
	}
	return ImageInfo{Ref: ref, Present: true, LocalOnly: len(res.RepoDigests) == 0, Arch: normalizeArch(res.Architecture)}, nil
}

// PullImage pulls ref on the environment and waits for it.
func (h dockerHosts) PullImage(ctx context.Context, envID, ref string) error {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*docker.CallTimeout)
	defer cancel()
	resp, err := cli.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pulling %s: %w", ref, err)
	}
	defer func() {
		if cerr := resp.Close(); cerr != nil {
			slog.Debug("envmigrate: closing the pull stream failed", "error", cerr)
		}
	}()
	if err := resp.Wait(ctx); err != nil {
		return fmt.Errorf("pulling %s: %w", ref, err)
	}
	return nil
}

// emptyScript exits 0 when /data holds nothing at all.
const emptyScript = `[ -z "$(ls -A /data)" ]`

func (h dockerHosts) runHelper(ctx context.Context, envID string, spec helperctr.Spec, cmd []string) (int64, string, error) {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return 0, "", err
	}
	img, err := helperctr.Resolve(ctx, cli)
	if err != nil {
		return 0, "", err
	}
	spec.Purpose, spec.Image = helperPurpose, img
	return helperctr.Run(ctx, cli, spec, cmd)
}

// VolumeState inspects a volume and, when it exists, checks it for content with a read-only helper.
func (h dockerHosts) VolumeState(ctx context.Context, envID, name string) (bool, bool, string, error) {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return false, false, "", err
	}
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	res, err := cli.VolumeInspect(callCtx, name, client.VolumeInspectOptions{})
	cancel()
	if cerrdefs.IsNotFound(err) {
		return false, true, "", nil
	}
	if err != nil {
		return false, false, "", fmt.Errorf("inspecting volume %s: %w", name, err)
	}
	code, _, err := h.runHelper(ctx, envID, helperctr.Spec{Volume: name, Target: "/data", ReadOnly: true}, []string{"sh", "-c", emptyScript})
	if err != nil {
		return true, false, "", err
	}
	return true, code == 0, res.Volume.Labels[MigrationLabel], nil
}

// FolderEmpty checks a host folder with a read-only bind; a folder that does not exist is empty.
func (h dockerHosts) FolderEmpty(ctx context.Context, envID, path string) (bool, error) {
	code, _, err := h.runHelper(ctx, envID, helperctr.Spec{Binds: []helperctr.Bind{{Source: path, Target: "/data"}}}, []string{"sh", "-c", emptyScript})
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "no such file") {
			return true, nil
		}
		return false, err
	}
	return code == 0, nil
}

// CreateVolume creates name on the environment with like's driver and labels plus the migration label.
func (h dockerHosts) CreateVolume(ctx context.Context, envID string, like VolumeInfo, migrationID string) error {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return err
	}
	labels := map[string]string{}
	for k, v := range like.Labels {
		labels[k] = v
	}
	labels[MigrationLabel] = migrationID
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if _, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: like.Name, Driver: like.Driver, Labels: labels}); err != nil {
		return fmt.Errorf("creating volume %s: %w", like.Name, err)
	}
	return nil
}

// EmptyVolume deletes everything inside a volume with a writable helper; only a resume calls it, and
// only on a volume carrying this migration's label.
func (h dockerHosts) EmptyVolume(ctx context.Context, envID, name string) error {
	code, out, err := h.runHelper(ctx, envID, helperctr.Spec{Volume: name, Target: "/data"},
		[]string{"sh", "-c", `find /data -mindepth 1 -maxdepth 1 -exec rm -rf {} +`})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("emptying volume %s exited %d: %s", name, code, out)
	}
	return nil
}

// RemoveVolume removes a volume; one that is already gone is not an error.
func (h dockerHosts) RemoveVolume(ctx context.Context, envID, name string) error {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if _, err := cli.VolumeRemove(ctx, name, client.VolumeRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("removing volume %s: %w", name, err)
	}
	return nil
}

// FillVolume writes mib MiB of random data into a probe volume for the throughput measurement.
func (h dockerHosts) FillVolume(ctx context.Context, envID, name string, mib int) error {
	code, out, err := h.runHelper(ctx, envID, helperctr.Spec{Volume: name, Target: "/data"},
		[]string{"dd", "if=/dev/urandom", "of=/data/probe", "bs=1048576", "count=" + strconv.Itoa(mib)})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("filling probe volume exited %d: %s", code, out)
	}
	return nil
}

// StartContainer starts a container (a source container a rollback brings back).
func (h dockerHosts) StartContainer(ctx context.Context, envID, id string) error {
	cli, err := h.cli(ctx, envID)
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

// DisableRestart records each container's restart policy and sets it to "no".
func (h dockerHosts) DisableRestart(ctx context.Context, envID string, ids []string) (map[string]RestartPolicy, error) {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return nil, err
	}
	out := map[string]RestartPolicy{}
	// bounded by the containers of one stack
	for _, id := range ids {
		callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
		ins, err := cli.ContainerInspect(callCtx, id, client.ContainerInspectOptions{})
		if err != nil {
			cancel()
			return out, fmt.Errorf("inspecting container %s: %w", id, err)
		}
		if ins.Container.HostConfig != nil {
			rp := ins.Container.HostConfig.RestartPolicy
			out[id] = RestartPolicy{Name: string(rp.Name), MaxRetry: rp.MaximumRetryCount}
		}
		_, err = cli.ContainerUpdate(callCtx, id, client.ContainerUpdateOptions{
			RestartPolicy: &container.RestartPolicy{Name: container.RestartPolicyDisabled},
		})
		cancel()
		if err != nil {
			return out, fmt.Errorf("disabling the restart policy of %s: %w", id, err)
		}
	}
	return out, nil
}

// RestoreRestart puts the recorded policies back; a container that is gone is skipped.
func (h dockerHosts) RestoreRestart(ctx context.Context, envID string, policies map[string]RestartPolicy) error {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return err
	}
	var errs []error
	for id, p := range policies {
		if p.Name == "" {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
		_, err := cli.ContainerUpdate(callCtx, id, client.ContainerUpdateOptions{
			RestartPolicy: &container.RestartPolicy{Name: container.RestartPolicyMode(p.Name), MaximumRetryCount: p.MaxRetry},
		})
		cancel()
		if err != nil && !cerrdefs.IsNotFound(err) {
			errs = append(errs, fmt.Errorf("restoring the restart policy of %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// symlinkScript exits 0 when $1 is missing or resolves to itself, i.e. no part of it is a link.
const symlinkScript = `[ ! -e "$1" ] && [ ! -L "$1" ] && exit 0; [ "$(readlink -f "$1")" = "$1" ]`

// Symlinked binds the path's top-level folder read-only and resolves the rest inside it.
func (h dockerHosts) Symlinked(ctx context.Context, envID, p string) (bool, error) {
	parts := strings.SplitN(strings.TrimPrefix(path.Clean(p), "/"), "/", 2)
	if len(parts) < 2 || parts[1] == "" {
		return false, nil
	}
	spec := helperctr.Spec{Binds: []helperctr.Bind{{Source: "/" + parts[0], Target: "/h"}}}
	code, _, err := h.runHelper(ctx, envID, spec, []string{"sh", "-c", symlinkScript, "sh", "/h/" + parts[1]})
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "no such file") {
			return false, nil
		}
		return false, err
	}
	return code != 0, nil
}

// maxLinkHops is how many links ResolveTop follows before it gives up and the folder is refused.
const maxLinkHops = 8

// resolveTopScript follows the link chain at /h/$1 (one top-level entry of the host root bound at /h),
// printing each hop as a host path, then the fully resolved path; it exits 3 past $2 hops. An absolute
// hop is re-rooted under /h; a relative one resolves against the folder of the link.
const resolveTopScript = `p="/h/$1"; i=0
while [ -L "$p" ]; do
  i=$((i+1)); [ "$i" -gt "$2" ] && exit 3
  t="$(readlink "$p")" || exit 4
  case "$t" in /*) p="/h$t";; *) p="$(dirname "$p")/$t";; esac
  echo "${p#/h}"
done
r="$(readlink -f "$p" 2>/dev/null)" && echo "${r#/h}"
exit 0`

// ResolveTop runs resolveTopScript in a helper that binds the host root read-only (no network, no
// capabilities, readlink and dirname only) and returns the original path plus every landing place.
func (h dockerHosts) ResolveTop(ctx context.Context, envID, p string) ([]string, error) {
	clean := path.Clean(p)
	parts := strings.SplitN(strings.TrimPrefix(clean, "/"), "/", 2)
	if parts[0] == "" {
		return []string{clean}, nil
	}
	spec := helperctr.Spec{Binds: []helperctr.Bind{{Source: "/", Target: "/h"}}}
	code, out, err := h.runHelper(ctx, envID, spec,
		[]string{"sh", "-c", resolveTopScript, "sh", parts[0], strconv.Itoa(maxLinkHops)})
	if err != nil {
		return nil, err
	}
	if code == 3 {
		return nil, fmt.Errorf("/%s is a chain of more than %d links", parts[0], maxLinkHops)
	}
	if code != 0 {
		return nil, fmt.Errorf("resolving /%s exited %d", parts[0], code)
	}
	rest := ""
	if len(parts) == 2 {
		rest = parts[1]
	}
	return landings(clean, strings.Split(strings.TrimSpace(out), "\n"), rest), nil
}

// landings joins the remainder of the path to each hop the script printed, with the original first.
func landings(original string, hops []string, rest string) []string {
	out := []string{original}
	for _, hop := range hops {
		hop = strings.TrimSpace(hop)
		if hop == "" {
			continue
		}
		if !strings.HasPrefix(hop, "/") {
			hop = "/" + hop
		}
		out = append(out, path.Join(path.Clean(hop), rest))
	}
	return out
}

// RemoveContainer force-removes a container and keeps its volumes.
func (h dockerHosts) RemoveContainer(ctx context.Context, envID, id string) error {
	cli, err := h.cli(ctx, envID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	if _, err := cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("removing container %s: %w", id, err)
	}
	return nil
}
