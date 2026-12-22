// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
	"github.com/rs/xid"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// secretOwnerLabel records on a container the id that owns its sealed secret volume. It is an xid
// minted at the first file-mode build and kept across recreates, never the container's name, so a
// container that takes a deleted one's name cannot claim its volume.
const secretOwnerLabel = "com.mcharbor.secret-owner" //nolint:gosec // G101 false positive: a Docker label key, not a credential

// ErrSealedMountEdit refuses a mount edit that names a secret volume by hand; the volume is
// managed by secret file mode and is never an editable mount.
var ErrSealedMountEdit = fmt.Errorf("%w: a sealed secret volume is managed by secret file mode", ErrInvalidMount)

// ErrSealedMove refuses moving a container that mounts a sealed volume to another environment;
// the target is deployed there and rematerialised from the vault instead.
var ErrSealedMove = errors.New("a container with a sealed secret volume cannot be moved")

// sealedPort holds the sealed-secrets contract the module was mounted with; nil means plain storage.
// It is package-level because the composition root builds several Services outside the module, and
// every one of them must write to the same storage.
var sealedPort atomic.Pointer[sealedsecrets.Port]

// setSealedSecrets records the sealed-secrets port; nil clears it.
func setSealedSecrets(p sealedsecrets.Port) {
	if p == nil {
		sealedPort.Store(nil)
		return
	}
	sealedPort.Store(&p)
}

// sealedAtRest returns where an environment's sealed volumes live; plain without the secrets module.
func sealedAtRest(ctx context.Context, envID string) (docker.AtRest, error) {
	p := sealedPort.Load()
	if p == nil {
		return docker.AtRest{Mode: docker.AtRestPlain}, nil
	}
	at, err := (*p).AtRest(ctx, envID)
	if err != nil {
		return docker.AtRest{}, fmt.Errorf("reading sealed storage of environment %s: %w", envID, err)
	}
	return docker.AtRest{Mode: at.Mode, Root: at.Root}, nil
}

// volumeOwnerOf returns the id that owns a container's sealed volume: the label when set, else a
// fresh xid when the build is in file mode, else none.
func volumeOwnerOf(labels map[string]string, fileMode bool) string {
	if owner := labels[secretOwnerLabel]; owner != "" {
		return owner
	}
	if fileMode {
		return xid.New().String()
	}
	return ""
}

// sealedDocker is the daemon surface the lock checks need, so tests can fake it.
type sealedDocker interface {
	docker.VolumeInspector
	ContainerInspect(ctx context.Context, id string, opts client.ContainerInspectOptions) (client.ContainerInspectResult, error)
}

// hostConfigVolumes lists the named volumes a host config mounts: structured volume mounts and the
// source of every bind that is not a host path.
func hostConfigVolumes(hc *container.HostConfig) []string {
	if hc == nil {
		return nil
	}
	var names []string
	for _, m := range hc.Mounts {
		if m.Type == mount.TypeVolume && m.Source != "" {
			names = append(names, m.Source)
		}
	}
	for _, b := range hc.Binds {
		src, _, _ := strings.Cut(b, ":")
		if src == "" || strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~") {
			continue
		}
		names = append(names, src)
	}
	return names
}

// checkSealedHostConfig refuses a host config that mounts a sealed volume owner does not hold, by
// name or through volumes-from. An empty owner refuses every sealed volume.
func (s *Service) checkSealedHostConfig(ctx context.Context, cli sealedDocker, owner string, hc *container.HostConfig) error {
	names := hostConfigVolumes(hc)
	if hc != nil {
		for _, from := range hc.VolumesFrom {
			src, _, _ := strings.Cut(from, ":")
			callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
			res, err := cli.ContainerInspect(callCtx, src, client.ContainerInspectOptions{})
			cancel()
			if err != nil {
				return fmt.Errorf("inspecting %s to check its volumes: %w", src, err)
			}
			for _, m := range res.Container.Mounts {
				if m.Type == mount.TypeVolume {
					names = append(names, m.Name)
				}
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	if err := docker.CheckSealedMounts(ctx, cli, owner, slices.Compact(names)); err != nil {
		slog.Warn("containers: refusing a definition that mounts a sealed volume", "owner", owner, "error", err)
		return err
	}
	return nil
}

// refuseSealedMove returns ErrSealedMove when the container mounts any sealed volume. Moving would
// copy the volume's bytes to another host; the target is rematerialised from the vault instead.
func refuseSealedMove(ctx context.Context, cli sealedDocker, info container.InspectResponse) error {
	var names []string
	for _, m := range info.Mounts {
		if m.Type == mount.TypeVolume && m.Name != "" {
			names = append(names, m.Name)
		}
	}
	err := docker.CheckSealedMounts(ctx, cli, "", names)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, docker.ErrSealedNotOwner), errors.Is(err, docker.ErrSealedNoOwner):
		slog.Warn("containers: refusing to move a container that mounts a sealed volume", "container", info.ID, "error", err)
		return ErrSealedMove
	default:
		return err
	}
}

// dataRootPaths returns the host paths of a container's binds and volumes under root, and whether
// any is a named volume. A sealed volume's folder is skipped: its bytes are never a path to copy.
func dataRootPaths(mounts []container.MountPoint, root string) ([]string, bool) {
	var paths []string
	namedVolume := false
	for _, m := range mounts {
		if m.Type == mount.TypeVolume && docker.IsSecretVolumeName(m.Name) {
			continue
		}
		src := path.Clean(strings.ReplaceAll(m.Source, "\\", "/"))
		if (m.Type == mount.TypeBind || m.Type == mount.TypeVolume) && underDataRootPrefix(src, root) {
			paths = append(paths, src)
			namedVolume = namedVolume || m.Type == mount.TypeVolume
		}
	}
	return paths, namedVolume
}

// checkReplacementSealed refuses a recreate whose replacement spec, edited mounts included, would
// mount a sealed volume other than the container's own. The container's own secret mount is
// dropped first, because recreate strips and re-adds it from the owner label.
func (s *Service) checkReplacementSealed(ctx context.Context, cli sealedDocker, info container.InspectResponse, req RecreateRequest, image string, mounts *[]MountEdit, owner string) error {
	_, hc, _, err := replacementContainerSpec(info, req, image, mounts)
	if err != nil {
		// The same spec failure is reported where the replacement is built, with its own message.
		return nil //nolint:nilerr // reported by the caller that builds the spec
	}
	own := *hc
	own.Mounts = withoutSecretMount(slices.Clone(hc.Mounts))
	own.Binds = slices.DeleteFunc(slices.Clone(hc.Binds), func(b string) bool { return bindTarget(b) == secrets.SecretMountPath })
	return s.checkSealedHostConfig(ctx, cli, owner, &own)
}

// refuseSealedSource refuses a data copy, measure or checksum over a sealed volume; its bytes are
// read only through the sealed view route.
func refuseSealedSource(ctx context.Context, cli sealedDocker, src containersc.Source) error {
	if src.Volume == "" {
		return nil
	}
	if err := docker.CheckSealedMounts(ctx, cli, "", []string{src.Volume}); err != nil {
		slog.Warn("containers: refusing a data copy over a sealed volume", "error", err)
		return err
	}
	return nil
}

// staleSecretOwner names the owner whose secret volume a finished recreate must remove, or "". With
// file mode off it is the previous owner (the name for a container built before the owner label);
// with it on, only a legacy name-keyed volume that the new id-keyed one replaced.
func staleSecretOwner(fileMode bool, previousOwner, volumeOwner, name string) string {
	switch {
	case !fileMode && previousOwner != "":
		return previousOwner
	case !fileMode:
		return name
	case previousOwner == "" && volumeOwner != name:
		return name
	}
	return ""
}

// clearRematerialiseMark drops volume's "redeploy needed" mark once a deploy has rewritten it under
// the environment's current storage; a failure is logged, because the mark only drives a notice.
func clearRematerialiseMark(ctx context.Context, envID, volume string) {
	p := sealedPort.Load()
	if p == nil {
		return
	}
	if err := (*p).ClearRematerialise(ctx, envID, volume); err != nil {
		slog.Warn("clearing the sealed rematerialise mark failed", "env", envID, "volume", volume, "error", err)
	}
}

// withClearHelperImage gives a TPM at-rest the pinned helper image its clear step runs: that step
// needs a shell, which the container's own image may lack (distroless). When the helper image cannot be
// had, the clear runs on the container's image as before, and refuses the deploy if that has no shell.
func withClearHelperImage(ctx context.Context, cli *client.Client, at docker.AtRest) docker.AtRest {
	if at.Mode != docker.AtRestTPM {
		return at
	}
	img, err := helperctr.Resolve(ctx, cli)
	if err != nil {
		slog.Warn("sealed storage: helper image unavailable, clearing with the container's own image", "error", err)
		return at
	}
	at.HelperImage = img
	return at
}

// sealedDeleteImage resolves, only when RemoveSecretVolume asks, the pinned helper image that deletes a
// TPM secret volume's files once the volume is gone; "" (logged) leaves them, and RemoveSecretVolume reports that.
func sealedDeleteImage(cli *client.Client) func(context.Context) string {
	return func(ctx context.Context) string {
		img, err := helperctr.Resolve(ctx, cli)
		if err != nil {
			slog.Warn("sealed storage: helper image unavailable for deleting secret files", "error", err)
			return ""
		}
		return img
	}
}

// needsRematerialise reports whether a storage mode change marked volume and no deploy has rewritten
// it yet. A failed lookup counts as marked: the caller then recreates, which is always safe.
func needsRematerialise(ctx context.Context, envID, volume string) bool {
	p := sealedPort.Load()
	if p == nil {
		return false
	}
	pending, err := (*p).PendingRematerialise(ctx, envID, volume)
	if err != nil {
		slog.Warn("reading the sealed rematerialise mark failed; recreating instead of refreshing in place",
			"env", envID, "volume", volume, "error", err)
		return true
	}
	return pending
}
