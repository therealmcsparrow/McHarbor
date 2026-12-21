// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// sealedViewPurpose labels the helpers the sealed view creates.
const sealedViewPurpose = "sealed-view"

// sealedViewMount is where a view helper mounts the sealed volume, read-only.
const sealedViewMount = "/sealed"

// Limits on what one view returns: a sealed volume holds a handful of small secret files.
const (
	sealedMaxFiles     = 1000
	sealedMaxFileBytes = 1 << 20
)

// Reasons a host cannot have the TPM opt-in, shown next to the disabled setting.
const (
	tpmReasonNotLinux      = "not_linux"
	tpmReasonDockerDesktop = "docker_desktop"
	tpmReasonUnreachable   = "unreachable"
)

// Errors the sealed view maps onto codes.
var (
	errSealedPathInvalid = errors.New("sealed path is not a file inside the volume")
	errSealedNotReadable = errors.New("no sealed volume of this owner")
	errSealedTooLarge    = errors.New("sealed content exceeds the view limit")
)

// sealedDocker is the slice of the Docker client the sealed routes need; every call is a plain
// request or a streamed body, so it travels the remote-agent transport unchanged.
type sealedDocker interface {
	helperctr.Docker
	VolumeInspect(ctx context.Context, name string, opts client.VolumeInspectOptions) (client.VolumeInspectResult, error)
	VolumeList(ctx context.Context, opts client.VolumeListOptions) (client.VolumeListResult, error)
	CopyFromContainer(ctx context.Context, id string, opts client.CopyFromContainerOptions) (client.CopyFromContainerResult, error)
	Info(ctx context.Context, opts client.InfoOptions) (client.SystemInfoResult, error)
}

// SealedFile is one file of a sealed volume as the view lists it: a name and a size, never content.
type SealedFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// SealedFileContent is one sealed file's content, returned only after the view is audited.
type SealedFileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// cleanSealedPath accepts a relative path that stays inside the volume and returns it cleaned;
// anything absolute, empty, with a backslash or climbing out is refused.
func cleanSealedPath(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") {
		return "", errSealedPathInvalid
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", errSealedPathInvalid
		}
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errSealedPathInvalid
	}
	return clean, nil
}

// sealedVolumeOf returns the sealed volume of owner, refusing a volume that is missing, not sealed,
// or labelled for another owner; all three read as "nothing to view here".
func sealedVolumeOf(ctx context.Context, d sealedDocker, owner string) (string, error) {
	name := docker.SecretVolumeName(owner)
	callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := d.VolumeInspect(callCtx, name, client.VolumeInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return "", errSealedNotReadable
	}
	if err != nil {
		return "", fmt.Errorf("inspecting sealed volume %s: %w", name, err)
	}
	if !docker.IsSealedVolume(res.Volume.Labels) || owner == "" || res.Volume.Labels[docker.SecretVolumeOwnerLabel] != owner {
		return "", errSealedNotReadable
	}
	return name, nil
}

// withSealedHelper runs fn against a never-started helper that mounts volume read-only at sealedViewMount.
func withSealedHelper(ctx context.Context, d sealedDocker, volume string, fn func(ctx context.Context, id string) error) error {
	img, err := helperctr.Resolve(ctx, d)
	if err != nil {
		return err
	}
	spec := helperctr.Spec{Purpose: sealedViewPurpose, Volume: volume, Target: sealedViewMount, ReadOnly: true, Image: img}
	return helperctr.With(ctx, d, spec, fn)
}

// listSealedFiles names every regular file in volume with its size, at most sealedMaxFiles.
func listSealedFiles(ctx context.Context, d sealedDocker, volume string) ([]SealedFile, error) {
	out := []SealedFile{}
	err := withSealedHelper(ctx, d, volume, func(ctx context.Context, id string) error {
		callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
		defer cancel()
		res, err := d.CopyFromContainer(callCtx, id, client.CopyFromContainerOptions{SourcePath: sealedViewMount + "/"})
		if err != nil {
			return fmt.Errorf("copying the sealed listing: %w", err)
		}
		defer closeSealedStream(res.Content)
		tr := tar.NewReader(res.Content)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("reading the sealed listing: %w", err)
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			// The archive is rooted at the mount's own name; the file is what follows it.
			_, rel, ok := strings.Cut(h.Name, "/")
			if !ok || rel == "" {
				continue
			}
			if len(out) >= sealedMaxFiles {
				return nil
			}
			out = append(out, SealedFile{Name: rel, Size: h.Size})
		}
	})
	return out, err
}

// readSealedFile returns the content of the regular file rel in volume; a symlink, a folder or a
// file over sealedMaxFileBytes is refused.
func readSealedFile(ctx context.Context, d sealedDocker, volume, rel string) ([]byte, error) {
	var body []byte
	err := withSealedHelper(ctx, d, volume, func(ctx context.Context, id string) error {
		callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
		defer cancel()
		res, err := d.CopyFromContainer(callCtx, id, client.CopyFromContainerOptions{SourcePath: path.Join(sealedViewMount, rel)})
		if cerrdefs.IsNotFound(err) {
			return errSealedNotReadable
		}
		if err != nil {
			return fmt.Errorf("copying the sealed file: %w", err)
		}
		defer closeSealedStream(res.Content)
		if res.Stat.Mode&(fs.ModeSymlink|fs.ModeDir) != 0 {
			return errSealedPathInvalid
		}
		tr := tar.NewReader(res.Content)
		h, err := tr.Next()
		if err != nil {
			return fmt.Errorf("reading the sealed file header: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			return errSealedPathInvalid
		}
		if h.Size > sealedMaxFileBytes {
			return errSealedTooLarge
		}
		body = make([]byte, h.Size)
		if _, err := io.ReadFull(tr, body); err != nil {
			return fmt.Errorf("reading the sealed file: %w", err)
		}
		return nil
	})
	return body, err
}

func closeSealedStream(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("sealed view: closing an archive stream failed", "error", err)
	}
}

// sealedVolumeNames lists every sealed volume in the environment, for marking them after a mode change.
func sealedVolumeNames(ctx context.Context, d sealedDocker) ([]string, error) {
	callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := d.VolumeList(callCtx, client.VolumeListOptions{
		Filters: make(client.Filters).Add("label", docker.SecretVolumeLabel+"=true"),
	})
	if err != nil {
		return nil, fmt.Errorf("listing sealed volumes: %w", err)
	}
	names := make([]string, 0, len(res.Items))
	for _, v := range res.Items {
		if docker.IsSealedVolume(v.Labels) {
			names = append(names, v.Name)
		}
	}
	return names, nil
}

// tpmCapable decides from what the daemon reports whether the TPM opt-in may be offered: a Linux
// host that is not Docker Desktop. It cannot see the TPM2 chip itself; the native agent's status
// (Task 9) replaces this with a real check.
func tpmCapable(info system.Info) (bool, string) {
	if !strings.EqualFold(info.OSType, "linux") {
		return false, tpmReasonNotLinux
	}
	if strings.Contains(strings.ToLower(info.OperatingSystem), "docker desktop") {
		return false, tpmReasonDockerDesktop
	}
	return true, ""
}

// dockerTPMSupport asks the environment's daemon and applies tpmCapable; an unreachable daemon
// is unsupported, so the opt-in fails closed.
func dockerTPMSupport(ctx context.Context, d sealedDocker) (bool, string, error) {
	callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := d.Info(callCtx, client.InfoOptions{})
	if err != nil {
		return false, tpmReasonUnreachable, fmt.Errorf("reading daemon info: %w", err)
	}
	ok, reason := tpmCapable(res.Info)
	return ok, reason, nil
}
