// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	sdkclient "github.com/moby/moby/client"
)

// UnprivilegedExecUser is the numeric user a shell opens as in a container that
// mounts a sealed volume. Numeric so an image without a `nobody` passwd entry
// still works.
const UnprivilegedExecUser = "65534:65534"

// Storage modes a sealed volume can sit on.
const (
	AtRestPlain = "plain"
	AtRestTPM   = "tpm"
)

// sealedMarker is the file the host setup leaves on the unlocked sealed root;
// seeing it through a helper proves the encrypted folder is mounted.
const sealedMarker = ".mcharbor-sealed"

// sealedRootPath is where the sealed root is bind-mounted inside a helper.
const sealedRootPath = "/mcharbor-sealed-root"

// Refusals CheckSealedMounts and the TPM paths return, matched with errors.Is
// so a caller can map each to its own i18n code.
var (
	// ErrSealedNotOwner means a sealed volume belongs to another stack or container.
	ErrSealedNotOwner = errors.New("sealed volume is owned by another owner")
	// ErrSealedNoOwner means a sealed volume has no owner label, so it is refuse-all.
	ErrSealedNoOwner = errors.New("sealed volume has no owner")
	// ErrSealedRootMissing means the TPM sealed root is not available; never fall back to plain storage.
	ErrSealedRootMissing = errors.New("sealed storage root is not available")
)

// AtRest says where a sealed volume's bytes live on the host. Mode "plain" is
// Docker's own volume directory; "tpm" binds the volume into Root, a
// TPM-unlocked encrypted folder.
type AtRest struct {
	Mode string
	Root string
}

// VolumeInspector is the one Docker call CheckSealedMounts needs, so tests can
// fake it without a daemon.
type VolumeInspector interface {
	VolumeInspect(ctx context.Context, volumeID string, options sdkclient.VolumeInspectOptions) (sdkclient.VolumeInspectResult, error)
}

// IsSealedVolume reports whether a volume's labels mark it as a sealed secret
// volume; the seeder label is deliberately not a seal.
func IsSealedVolume(labels map[string]string) bool {
	return labels[SecretVolumeLabel] == "true"
}

// CheckSealedMounts refuses a definition that mounts a sealed volume owned by
// someone else. The owner is an id, so a new stack reusing a deleted stack's
// name cannot claim its volume; a sealed volume with no owner refuses everyone.
func CheckSealedMounts(ctx context.Context, cli VolumeInspector, owner string, volumeNames []string) error {
	for _, name := range volumeNames {
		if err := checkSealedMount(ctx, cli, owner, name); err != nil {
			return err
		}
	}
	return nil
}

func checkSealedMount(ctx context.Context, cli VolumeInspector, owner, name string) error {
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()

	res, err := cli.VolumeInspect(ctx, name, sdkclient.VolumeInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			// Not created yet, so there is nothing sealed to claim.
			return nil
		}
		return fmt.Errorf("inspecting volume %s: %w", name, err)
	}
	if !IsSealedVolume(res.Volume.Labels) {
		return nil
	}
	have := res.Volume.Labels[SecretVolumeOwnerLabel]
	if have == "" {
		return fmt.Errorf("volume %s: %w", name, ErrSealedNoOwner)
	}
	if owner == "" || have != owner {
		return fmt.Errorf("volume %s: %w", name, ErrSealedNotOwner)
	}
	return nil
}

// SealedMountDestinations returns where a container mounts sealed volumes. A
// mount point carries no labels, so a sealed volume is recognised by the
// name SecretVolumeName gives it.
func SealedMountDestinations(info container.InspectResponse) []string {
	var out []string
	for _, m := range info.Mounts {
		if m.Type == mount.TypeVolume && strings.HasPrefix(m.Name, secretVolumeNamePrefix) {
			out = append(out, m.Destination)
		}
	}
	return out
}

// CheckSealedRoot confirms the sealed root is mounted by looking for the setup
// marker through a never-started helper with root bind-mounted. A missing root
// returns ErrSealedRootMissing so the caller fails closed.
func CheckSealedRoot(ctx context.Context, cli *sdkclient.Client, image, root string) error {
	if root == "" {
		return fmt.Errorf("no sealed root configured: %w", ErrSealedRootMissing)
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()

	helperID, cleanup, err := createRootHelper(ctx, cli, image, root)
	if err != nil {
		return err
	}
	defer cleanup()

	if _, err := cli.ContainerStatPath(ctx, helperID, sdkclient.ContainerStatPathOptions{
		Path: path.Join(sealedRootPath, sealedMarker),
	}); err != nil {
		if cerrdefs.IsNotFound(err) {
			return fmt.Errorf("marker %s not visible under %s: %w", sealedMarker, root, ErrSealedRootMissing)
		}
		return fmt.Errorf("checking sealed root %s: %w", root, err)
	}
	return nil
}

// createRootHelper creates a never-started helper with root bind-mounted at
// sealedRootPath and returns its id and a cleanup that removes it.
func createRootHelper(ctx context.Context, cli *sdkclient.Client, image, root string) (string, func(), error) {
	helper, err := cli.ContainerCreate(ctx, sdkclient.ContainerCreateOptions{Config: &container.Config{
		Image:      image,
		Entrypoint: []string{"/nonexistent-mcharbor-secret-seeder"},
		Labels:     map[string]string{SecretVolumeLabel: "seeder"},
	}, HostConfig: &container.HostConfig{
		Mounts: []mount.Mount{{Type: mount.TypeBind, Source: root, Target: sealedRootPath}},
	}})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "does not exist") {
			return "", nil, fmt.Errorf("sealed root %s: %w", root, ErrSealedRootMissing)
		}
		return "", nil, fmt.Errorf("creating sealed root helper: %w", err)
	}
	cleanup := func() {
		removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), CallTimeout)
		defer cancel()
		if _, err := cli.ContainerRemove(removeCtx, helper.ID, sdkclient.ContainerRemoveOptions{Force: true}); err != nil {
			slog.Warn("removing sealed root helper failed", "error", err)
		}
	}
	return helper.ID, cleanup, nil
}

// ensureSealedDir creates the per-volume directory (0700, root) under the
// sealed root through a helper, so the bind volume has a device to point at.
func ensureSealedDir(ctx context.Context, cli *sdkclient.Client, image, root, name string) error {
	helperID, cleanup, err := createRootHelper(ctx, cli, image, root)
	if err != nil {
		return err
	}
	defer cleanup()

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeDir,
		Name:     name + "/",
		Mode:     0o700,
		ModTime:  time.Unix(0, 0),
	}); err != nil {
		return fmt.Errorf("writing sealed dir header for %s: %w", name, err)
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("closing sealed dir tar: %w", err)
	}
	if _, err := cli.CopyToContainer(ctx, helperID, sdkclient.CopyToContainerOptions{DestinationPath: sealedRootPath, Content: &buf}); err != nil {
		return fmt.Errorf("creating sealed dir %s under %s: %w", name, root, err)
	}
	return nil
}
