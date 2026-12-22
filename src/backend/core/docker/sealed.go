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
	return runSealedDirScript(ctx, cli, image, root, name, "find $1 -mindepth 1 -delete", "clearing")
}

// deleteSealedDir removes the per-volume directory and everything in it, once
// its volume is gone, so a removed owner leaves no secret under the sealed root.
func deleteSealedDir(ctx context.Context, cli *sdkclient.Client, image, root, name string) error {
	return runSealedDirScript(ctx, cli, image, root, name, "rm -rf -- $1", "deleting")
}

func runSealedDirScript(ctx context.Context, cli *sdkclient.Client, image, root, name, script, verb string) error {
	// The directory name is built by SecretVolumeName, which only emits
	// [A-Za-z0-9._-], so it needs no quoting.
	if !IsSecretVolumeName(name) || strings.ContainsAny(name, "/") {
		return fmt.Errorf("%s sealed dir: %q is not a secret volume name", verb, name)
	}
	return runRootScript(ctx, cli, image, root, verb+" sealed dir "+name, script, path.Join(sealedRootPath, name))
}

// runRootScript runs script in a helper of image with root bind-mounted at sealedRootPath, passing
// args as $1.., and fails unless it exits 0.
func runRootScript(ctx context.Context, cli *sdkclient.Client, image, root, what, script string, args ...string) error {
	helperID, cleanup, err := createRootHelper(ctx, cli, image, root,
		append([]string{"/bin/sh", "-c", script, "sh"}, args...)...)
	if err != nil {
		return err
	}
	defer cleanup()

	if _, err := cli.ContainerStart(ctx, helperID, sdkclient.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	wait := cli.ContainerWait(ctx, helperID, sdkclient.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case err := <-wait.Error:
		return fmt.Errorf("waiting for %s: %w", what, err)
	case res := <-wait.Result:
		if res.StatusCode != 0 {
			return fmt.Errorf("%s exited with status %d", what, res.StatusCode)
		}
	}
	return nil
}

// sealedOrphanSweepScript deletes each secret volume directory directly under $1 whose inode changed
// more than ten minutes ago and that is not named in $2...: a deploy creates its directory just before
// the volume, and ctime (unlike the mtime a tar extraction sets to 1970) cannot be backdated.
const sealedOrphanSweepScript = `cd "$1" || exit 1
shift
find . -mindepth 1 -maxdepth 1 -type d -name '` + secretVolumeNamePrefix + `*' -cmin +10 | while read -r d; do
	n=${d#./}
	keep=0
	for k in "$@"; do [ "$k" = "$n" ] && keep=1; done
	[ "$keep" = 1 ] || rm -rf -- "$n"
done`

// SweepSealedDirs deletes the directories under a TPM root that no name in keep binds any more: a
// secret volume removed while a container still held it, or by hand, leaves its plaintext files
// behind. keep must hold the secret volumes of every daemon that may share root.
func SweepSealedDirs(ctx context.Context, cli *sdkclient.Client, helperImage, root string, keep []string) error {
	if root == "" || helperImage == "" {
		return errors.New("sweeping sealed dirs needs a root and a helper image")
	}
	args := append([]string{sealedRootPath}, keep...)
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	return runRootScript(ctx, cli, helperImage, root, "sweeping sealed dirs under "+root, sealedOrphanSweepScript, args...)
}

// RemoveIdleSecretVolumes removes the secret volumes no container mounts that were created more than
// minAge before now. Every deploy recreates its secret volume, so an unmounted one is never reused;
// minAge covers the gap between seeding a volume and compose starting the containers that mount it.
func RemoveIdleSecretVolumes(ctx context.Context, cli *sdkclient.Client, minAge time.Duration, now time.Time) (int, error) {
	listCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	list, err := cli.VolumeList(listCtx, sdkclient.VolumeListOptions{
		Filters: make(sdkclient.Filters).Add("label", SecretVolumeLabel+"=true").Add("dangling", "true"),
	})
	cancel()
	if err != nil {
		return 0, fmt.Errorf("listing idle secret volumes: %w", err)
	}
	removed := 0
	for _, v := range list.Items {
		created, err := time.Parse(time.RFC3339, v.CreatedAt)
		if !IsSealedVolume(v.Labels) || !IsSecretVolumeName(v.Name) || err != nil || now.Sub(created) < minAge {
			continue
		}
		rmCtx, rmCancel := context.WithTimeout(ctx, CallTimeout)
		_, err = cli.VolumeRemove(rmCtx, v.Name, sdkclient.VolumeRemoveOptions{})
		rmCancel()
		if err != nil {
			if cerrdefs.IsNotFound(err) || cerrdefs.IsConflict(err) {
				continue
			}
			return removed, fmt.Errorf("removing idle secret volume %s: %w", v.Name, err)
		}
		removed++
	}
	return removed, nil
}
