// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ErrContextEscape reports a symlink in the build context whose target leaves
// the context, which the daemon would otherwise follow on the builder's disk.
var ErrContextEscape = errors.New("a symlink in the build context points outside it")

// ErrContextTooLarge reports a context over the byte or file bound.
var ErrContextTooLarge = errors.New("the build context is too large")

// ErrDockerfileMissing reports a Dockerfile path that names no file in the context.
var ErrDockerfileMissing = errors.New("the Dockerfile was not found in the build context")

// contextLimits bounds the tar sent to the builder; the defaults are generous
// for a source tree and small enough that the agent transport can carry them.
type contextLimits struct {
	maxBytes int64
	maxFiles int
}

func defaultContextLimits() contextLimits {
	return contextLimits{maxBytes: 512 << 20, maxFiles: 50000}
}

// treeFile is the part of a git file the tar writer needs, so a test can feed
// it a tree without a repository.
type treeFile struct {
	name   string
	mode   filemode.FileMode
	size   int64
	open   func() (io.ReadCloser, error)
	target func() (string, error)
}

// contextFiles lists the files of commit under contextPath and checks that
// dockerfile exists inside it.
func contextFiles(commit *object.Commit, contextPath, dockerfile string) ([]treeFile, error) {
	tree, err := commit.Tree()
	if err != nil {
		return nil, fmt.Errorf("reading the commit tree: %w", err)
	}
	if contextPath != "" && contextPath != "." {
		tree, err = tree.Tree(contextPath)
		if err != nil {
			return nil, fmt.Errorf("context path %s is not a directory at this commit: %w", contextPath, err)
		}
	}
	// An empty dockerfile is a buildpack build: the plan step generates what builds the image.
	if _, err := tree.File(dockerfile); dockerfile != "" && err != nil {
		return nil, fmt.Errorf("%w: %s", ErrDockerfileMissing, dockerfile)
	}
	var files []treeFile
	err = tree.Files().ForEach(func(f *object.File) error {
		file := f
		files = append(files, treeFile{
			name: file.Name, mode: file.Mode, size: file.Size,
			open:   file.Reader,
			target: file.Contents,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking the build context: %w", err)
	}
	return files, nil
}

// writeContextTar writes files as an uncompressed tar the daemon accepts as a
// build context. Symlinks are kept only when they resolve inside the context;
// submodules are absent from the tree walk and so never sent.
func writeContextTar(w io.Writer, files []treeFile, limits contextLimits, mtime time.Time) error {
	if len(files) > limits.maxFiles {
		return fmt.Errorf("%w: %d files, over the %d file limit", ErrContextTooLarge, len(files), limits.maxFiles)
	}
	if err := checkContextNames(files); err != nil {
		return err
	}
	tw := tar.NewWriter(w)
	var total int64
	for _, f := range files {
		name := path.Clean(f.name)
		switch f.mode {
		case filemode.Symlink:
			target, err := f.target()
			if err != nil {
				return fmt.Errorf("reading symlink %s: %w", name, err)
			}
			if err := checkSymlink(name, target); err != nil {
				return err
			}
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: name, Linkname: target, Mode: 0o777, ModTime: mtime}); err != nil {
				return fmt.Errorf("writing the build context: %w", err)
			}
		case filemode.Regular, filemode.Executable, filemode.Deprecated:
			total += f.size
			if total > limits.maxBytes {
				return fmt.Errorf("%w: over the %d MiB limit", ErrContextTooLarge, limits.maxBytes>>20)
			}
			mode := int64(0o644)
			if f.mode == filemode.Executable {
				mode = 0o755
			}
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: f.size, Mode: mode, ModTime: mtime}); err != nil {
				return fmt.Errorf("writing the build context: %w", err)
			}
			if err := copyBlob(tw, f); err != nil {
				return err
			}
		default:
			continue
		}
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("finishing the build context: %w", err)
	}
	return nil
}

func copyBlob(w io.Writer, f treeFile) error {
	r, err := f.open()
	if err != nil {
		return fmt.Errorf("reading %s: %w", f.name, err)
	}
	defer func() { closeutil.Report(r.Close(), "blob") }()
	n, err := io.Copy(w, io.LimitReader(r, f.size))
	if err != nil {
		return fmt.Errorf("copying %s: %w", f.name, err)
	}
	if n != f.size {
		return fmt.Errorf("copying %s: short read", f.name)
	}
	return nil
}

// checkContextNames refuses a name outside the context, a name that appears twice and any
// entry below a symlink. Each link may be harmless alone, but a/b -> .. then a/b/c -> ..
// climbs out on disk, and a git tree can carry one name as both a link and a directory.
func checkContextNames(files []treeFile) error {
	seen := make(map[string]bool, len(files))
	links := map[string]bool{}
	for _, f := range files {
		name := path.Clean(f.name)
		if strings.HasPrefix(name, "/") || name == "." || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("%w: %s", ErrContextEscape, f.name)
		}
		if seen[name] {
			return fmt.Errorf("%w: %s appears twice", ErrContextEscape, name)
		}
		seen[name] = true
		if f.mode == filemode.Symlink {
			links[name] = true
		}
	}
	for _, f := range files {
		name := path.Clean(f.name)
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if links[dir] {
				return fmt.Errorf("%w: %s lies below the link %s", ErrContextEscape, name, dir)
			}
		}
	}
	return nil
}

// checkSymlink refuses an absolute target or one that climbs out of the
// context from the link's own directory.
func checkSymlink(name, target string) error {
	if target == "" || strings.HasPrefix(target, "/") || strings.Contains(target, `\`) {
		return fmt.Errorf("%w: %s -> %s", ErrContextEscape, name, target)
	}
	resolved := path.Clean(path.Join(path.Dir(name), target))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("%w: %s -> %s", ErrContextEscape, name, target)
	}
	return nil
}
