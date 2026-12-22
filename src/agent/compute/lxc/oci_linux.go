// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package lxc

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// maxOCIUnpackedBytes bounds what the layers may expand to. A layer is compressed,
// so the download cap alone does not stop a decompression bomb. A variable only so
// a test can shrink it; nothing assigns it in production.
var maxOCIUnpackedBytes int64 = 64 << 30

// maxSymlinkHops is the loop guard when resolving a path inside a rootfs.
const maxSymlinkHops = 40

const (
	whiteoutPrefix = ".wh."
	opaqueMarker   = ".wh..wh..opq"
)

// UnpackOCI builds a rootfs at target from OCI layers. fetch downloads the layers
// into a scratch directory this call owns and returns their paths in order; finish
// then runs on the finished tree, still private, and is where the init is written.
// Like UnpackRootfs, a failure leaves no partial tree behind.
//
// Every layer goes through the same extractor an uploaded rootfs does, so the
// name, symlink, hard-link and no-follow guards are the proven ones. Whiteouts are
// applied by a per-member hook, never written as files.
func UnpackOCI(
	ctx context.Context, target string, shift IDShift,
	fetch func(ctx context.Context, scratch string) ([]string, error),
	finish func(tree *RootTree) error,
) error {
	return populate(ctx, target, func(ctx context.Context, staging string) error {
		scratch := staging + ".layers"
		if err := os.Mkdir(scratch, 0o700); err != nil {
			return fmt.Errorf("lxc: creating the layer scratch directory: %w", err)
		}
		defer func() { errlog.Log(os.RemoveAll(scratch)) }()

		layers, err := fetch(ctx, scratch)
		if err != nil {
			return err
		}
		remaining := maxOCIUnpackedBytes
		for _, layer := range layers {
			used, err := unpackLayer(ctx, layer, staging, shift, remaining)
			if err != nil {
				return err
			}
			remaining -= used
		}
		tree := &RootTree{root: staging, shift: shift}
		return finish(tree)
	})
}

// unpackLayer applies one layer on top of the tree and returns how many bytes it expanded to.
func unpackLayer(ctx context.Context, layer, root string, shift IDShift, budget int64) (int64, error) {
	file, err := os.Open(layer)
	if err != nil {
		return 0, fmt.Errorf("lxc: opening a layer: %w", err)
	}
	defer func() { errlog.Close(file) }()

	stream, release, err := decompressedStream(file)
	if err != nil {
		return 0, err
	}
	defer release()

	counted := &budgetReader{r: stream, left: budget}
	hook := &layerHook{
		root:    root,
		tree:    &RootTree{root: root, shift: shift},
		guard:   newLayerGuard(func() int64 { return counted.left }),
		written: map[string]bool{},
	}
	if err := extractTarHook(ctx, counted, root, shift, hook.handle); err != nil {
		return 0, err
	}
	return budget - counted.left, nil
}

// budgetReader fails a read once the layers have expanded past their allowance.
type budgetReader struct {
	r    io.Reader
	left int64
}

func (b *budgetReader) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, fmt.Errorf("%w: the layers expand past %d bytes", ErrUnsafeArchive, maxOCIUnpackedBytes)
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.r.Read(p)
	b.left -= int64(n)
	return n, err
}

// layerHook applies the whiteouts of one layer.
type layerHook struct {
	root string
	tree *RootTree
	// guard counts members and charges declared sizes before a file is copied.
	guard *layerGuard
	// written holds every path this layer has produced, with its ancestors, so an
	// opaque marker that arrives late removes only what earlier layers left.
	written map[string]bool
}

func (h *layerHook) handle(header *tar.Header, rel string) (bool, error) {
	if err := h.guard.admit(header); err != nil {
		return false, err
	}
	dir, base := path.Dir(rel), path.Base(rel)
	if dir == "." {
		dir = ""
	}

	switch {
	case base == opaqueMarker:
		return true, h.clearDir(dir)
	case strings.HasPrefix(base, whiteoutPrefix):
		name := strings.TrimPrefix(base, whiteoutPrefix)
		if name == "" || name == "." || name == ".." {
			return false, fmt.Errorf("%w: whiteout %q names nothing removable", ErrUnsafeArchive, rel)
		}
		return true, h.remove(path.Join(dir, name))
	}

	h.written[rel] = true
	for parent := path.Dir(rel); parent != "." && parent != "/"; parent = path.Dir(parent) {
		h.written[parent] = true
	}
	return false, nil
}

// remove deletes one path from the tree if it is there. A symlinked parent is
// followed as the container would follow it, confined to the root, so a usrmerge
// image's whiteout under bin/ reaches usr/bin/; one that climbs out is an error.
func (h *layerHook) remove(rel string) error {
	if _, err := EntryPath(rel); err != nil {
		return err
	}
	parent, exists, err := h.tree.parentDir(rel, false)
	if err != nil || !exists {
		return err
	}
	// RemoveAll on a symlink removes the link, never its target.
	if err := os.RemoveAll(filepath.Join(parent, path.Base(rel))); err != nil {
		return fmt.Errorf("lxc: applying whiteout for %s: %w", rel, err)
	}
	return nil
}

// clearDir removes what earlier layers left in dir, keeping what this layer wrote.
func (h *layerHook) clearDir(dir string) error {
	if dir != "" {
		if _, err := EntryPath(dir); err != nil {
			return err
		}
	}
	abs := h.root
	if dir != "" {
		var err error
		if abs, err = h.tree.resolve("/"+dir, true); err != nil {
			return err
		}
	}
	info, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lxc: reading %s: %w", dir, err)
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return fmt.Errorf("lxc: reading %s: %w", dir, err)
	}
	for _, entry := range entries {
		child := path.Join(dir, entry.Name())
		if h.written[child] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(abs, entry.Name())); err != nil {
			return fmt.Errorf("lxc: applying an opaque directory at %s: %w", dir, err)
		}
	}
	return nil
}

// RootTree reads and writes inside one rootfs without ever leaving it. Every path is
// resolved component by component with symlinks interpreted against the rootfs's
// own root, so an image whose /sbin is an absolute symlink cannot redirect a write
// onto the host.
type RootTree struct {
	root  string
	shift IDShift
}

// Resolve maps a container path to the real path inside the rootfs, following
// symlinks as the container would and never climbing above the root. Missing
// components are returned as written, so a caller can create them.
func (t *RootTree) Resolve(containerPath string) (string, error) {
	return t.resolve(containerPath, false)
}

// parentDir resolves the directory that holds rel (a clean, relative member name),
// following symlinks as the container would, strictly confined to the root. When
// create is set the missing directories are made; otherwise present reports whether
// the directory exists. A parent that is not a directory is ErrUnsafeArchive.
func (t *RootTree) parentDir(rel string, create bool) (hostPath string, present bool, err error) {
	dir := path.Dir(rel)
	if dir == "." {
		return t.root, true, nil
	}
	hostPath, err = t.resolve("/"+dir, true)
	if err != nil {
		return "", false, err
	}
	if create {
		if err := t.mkdirAll(hostPath); err != nil {
			return "", false, err
		}
	}
	info, err := os.Lstat(hostPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return hostPath, false, nil
	case err != nil:
		return "", false, fmt.Errorf("lxc: reading %s: %w", dir, err)
	case !info.IsDir():
		return "", false, fmt.Errorf("%w: %s lies beneath the non-directory %s", ErrUnsafeArchive, rel, dir)
	}
	return hostPath, true, nil
}

// resolve is Resolve with an optional strict mode in which a ".." that would climb
// above the root is an error instead of being clamped, which is how an archive
// aimed outside the tree shows itself.
func (t *RootTree) resolve(containerPath string, strict bool) (string, error) {
	pending := splitPath(containerPath)
	resolved := []string{}
	hops := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(resolved) > 0 {
				resolved = resolved[:len(resolved)-1]
			} else if strict {
				return "", fmt.Errorf("%w: %s climbs above the rootfs", ErrUnsafeArchive, containerPath)
			}
			continue
		}
		candidate := filepath.Join(t.root, filepath.Join(resolved...), part)
		info, err := os.Lstat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			resolved = append(resolved, part)
			continue
		}
		if errors.Is(err, syscall.ENOTDIR) {
			return "", fmt.Errorf("%w: %s lies beneath a non-directory", ErrUnsafeArchive, containerPath)
		}
		if err != nil {
			return "", fmt.Errorf("lxc: reading %s: %w", containerPath, err)
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			resolved = append(resolved, part)
			continue
		}
		hops++
		if hops > maxSymlinkHops {
			return "", fmt.Errorf("%w: too many symlinks resolving %s", ErrUnsafeArchive, containerPath)
		}
		link, err := os.Readlink(candidate)
		if err != nil {
			return "", fmt.Errorf("lxc: reading a symlink under %s: %w", containerPath, err)
		}
		if path.IsAbs(link) {
			resolved = resolved[:0]
		}
		pending = append(splitPath(link), pending...)
	}
	return filepath.Join(t.root, filepath.Join(resolved...)), nil
}

func splitPath(p string) []string { return strings.Split(filepath.ToSlash(p), "/") }

// Exists reports whether containerPath resolves to something inside the rootfs.
func (t *RootTree) Exists(containerPath string) bool {
	hostPath, err := t.Resolve(containerPath)
	if err != nil {
		return false
	}
	_, err = os.Lstat(hostPath)
	return err == nil
}

// ReadFile reads a regular file, at most limit bytes of it; a missing file reads as "".
func (t *RootTree) ReadFile(containerPath string, limit int64) (string, error) {
	hostPath, err := t.Resolve(containerPath)
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(hostPath, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("lxc: opening %s: %w", containerPath, err)
	}
	defer func() { errlog.Close(file) }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", nil
	}
	body, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return "", fmt.Errorf("lxc: reading %s: %w", containerPath, err)
	}
	return string(body), nil
}

// WriteFile creates a regular file, replacing whatever was at the final component,
// and makes its missing parents. Everything is owned by the container's root.
func (t *RootTree) WriteFile(containerPath, content string, mode os.FileMode) error {
	hostPath, err := t.prepare(containerPath)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(hostPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return fmt.Errorf("lxc: creating %s: %w", containerPath, err)
	}
	_, writeErr := io.WriteString(file, content)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("lxc: writing %s: %w", containerPath, errors.Join(writeErr, closeErr))
	}
	if err := t.own(hostPath); err != nil {
		return err
	}
	if err := os.Chmod(hostPath, mode); err != nil {
		return fmt.Errorf("lxc: setting the mode of %s: %w", containerPath, err)
	}
	return nil
}

// Symlink creates a symlink at containerPath, replacing whatever was at it.
func (t *RootTree) Symlink(containerPath, target string) error {
	hostPath, err := t.prepare(containerPath)
	if err != nil {
		return err
	}
	if SymlinkEscapes(strings.TrimPrefix(containerPath, "/"), target) {
		return fmt.Errorf("%w: symlink %s -> %s points outside the rootfs", ErrUnsafeArchive, containerPath, target)
	}
	if err := os.Symlink(target, hostPath); err != nil {
		return fmt.Errorf("lxc: creating symlink %s: %w", containerPath, err)
	}
	return t.own(hostPath)
}

// prepare resolves the parent of containerPath, creates what is missing, removes
// whatever sits at the final component and returns the real path to create.
func (t *RootTree) prepare(containerPath string) (string, error) {
	clean := path.Clean("/" + containerPath)
	if clean == "/" {
		return "", fmt.Errorf("%w: %q is the root", ErrUnsafeArchive, containerPath)
	}
	parent, err := t.Resolve(path.Dir(clean))
	if err != nil {
		return "", err
	}
	if err := t.mkdirAll(parent); err != nil {
		return "", err
	}
	hostPath := filepath.Join(parent, path.Base(clean))
	if info, err := os.Lstat(hostPath); err == nil {
		if info.IsDir() {
			return "", fmt.Errorf("%w: %s is a directory", ErrUnsafeArchive, containerPath)
		}
		if err := os.Remove(hostPath); err != nil {
			return "", fmt.Errorf("lxc: replacing %s: %w", containerPath, err)
		}
	}
	return hostPath, nil
}

// mkdirAll creates the directories between the rootfs and hostPath, which Resolve
// already confined to it.
func (t *RootTree) mkdirAll(hostPath string) error {
	rel, err := filepath.Rel(t.root, hostPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %s is outside the rootfs", ErrUnsafeArchive, hostPath)
	}
	current := t.root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		if err := os.Mkdir(current, 0o755); err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return fmt.Errorf("lxc: creating %s: %w", current, err)
		}
		if err := t.own(current); err != nil {
			return err
		}
	}
	return nil
}

func (t *RootTree) own(hostPath string) error {
	uid, err := t.shift.UID(0)
	if err != nil {
		return err
	}
	gid, err := t.shift.GID(0)
	if err != nil {
		return err
	}
	if err := os.Lchown(hostPath, uid, gid); err != nil {
		return fmt.Errorf("lxc: owning %s: %w", hostPath, err)
	}
	return nil
}
