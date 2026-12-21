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
	// HelperImage is the pinned helper image the TPM clear step runs, since it needs a shell the
	// stack's own image may lack; empty falls back to the stack's image.
	HelperImage string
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

// IsSecretVolumeName reports whether name is one SecretVolumeName builds, so a mount list can be
// screened without asking the daemon for labels.
func IsSecretVolumeName(name string) bool {
	return strings.HasPrefix(name, secretVolumeNamePrefix)
}

// SealedMountDestinations returns where a container mounts sealed volumes. A
// mount point carries no labels, so a sealed volume is recognised by the
// name SecretVolumeName gives it.
func SealedMountDestinations(info container.InspectResponse) []string {
	var out []string
	for _, m := range info.Mounts {
		if m.Type == mount.TypeVolume && IsSecretVolumeName(m.Name) {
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

// createRootHelper creates a helper with root bind-mounted at sealedRootPath
// and returns its id and a cleanup that removes it. It is never started unless
// the caller passes an entrypoint and starts it.
func createRootHelper(ctx context.Context, cli *sdkclient.Client, image, root string, entrypoint ...string) (string, func(), error) {
	if len(entrypoint) == 0 {
		entrypoint = []string{"/nonexistent-mcharbor-secret-seeder"}
	}
	helper, err := cli.ContainerCreate(ctx, sdkclient.ContainerCreateOptions{Config: &container.Config{
		Image:      image,
		User:       "0",
		Entrypoint: entrypoint,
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

// ensureSealedDir creates the per-volume directory (0700, root) under the sealed root through a
// never-started helper of image, then empties it with a clearImage helper, which runs a shell.
func ensureSealedDir(ctx context.Context, cli *sdkclient.Client, image, clearImage, root, name string) error {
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
	return clearSealedDir(ctx, cli, clearImage, root, name)
}

// clearSealedDir empties the per-volume directory, keeping the 0700 directory
// itself, so a recreate never leaves a retired secret's old value on the host.
// It is the one helper that actually runs, so its image is the pinned helper (a shell and find); if it
// cannot clear the directory the deploy is refused rather than seeded over it.
func clearSealedDir(ctx context.Context, cli *sdkclient.Client, image, root, name string) error {
	// The directory name is built by SecretVolumeName, which only emits
	// [A-Za-z0-9._-], so it needs no quoting.
	helperID, cleanup, err := createRootHelper(ctx, cli, image, root,
		"/bin/sh", "-c", "find $1 -mindepth 1 -delete", "sh", path.Join(sealedRootPath, name))
	if err != nil {
		return err
	}
	defer cleanup()

	if _, err := cli.ContainerStart(ctx, helperID, sdkclient.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("clearing sealed dir %s: %w", name, err)
	}
	wait := cli.ContainerWait(ctx, helperID, sdkclient.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case err := <-wait.Error:
		return fmt.Errorf("waiting for sealed dir clear of %s: %w", name, err)
	case res := <-wait.Result:
		if res.StatusCode != 0 {
			return fmt.Errorf("clearing sealed dir %s exited with status %d", name, res.StatusCode)
		}
	}
	return nil
}
