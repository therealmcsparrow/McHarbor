// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
	"time"
)

// Limits of the file browser. Every one is enforced while the archive streams, not after.
const (
	// maxListEntries is the most entries one folder listing returns before it says truncated.
	maxListEntries = 1000
	// maxListScanBytes bounds the archive a listing reads: Docker archives a folder with all its
	// descendants, so a folder holding one huge file costs its size to list.
	maxListScanBytes = int64(128) << 20
	// maxDownloadBytes caps one file download and the content of one folder download.
	maxDownloadBytes = int64(512) << 20
	// maxEditBytes caps a file the text editor opens or saves.
	maxEditBytes = int64(1) << 20
	// maxUploadBytes caps one upload request, all files together.
	maxUploadBytes = int64(512) << 20
	// maxUploadFiles caps the files in one upload request.
	maxUploadFiles = 1000
)

// ErrFileTooLarge is returned when a file or folder is past the cap its operation allows.
var ErrFileTooLarge = errors.New("volumes: file is larger than this operation allows")

// errTarUnexpected is a daemon archive that does not hold what was asked for.
var errTarUnexpected = errors.New("volumes: the archive does not hold the requested entry")

// File types a listing reports.
const (
	FileTypeFile    = "file"
	FileTypeDir     = "dir"
	FileTypeSymlink = "symlink"
	FileTypeOther   = "other"
)

// FileEntry is one direct child of a listed folder.
type FileEntry struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Size       int64     `json:"size"`
	Mode       string    `json:"mode"`
	ModTime    time.Time `json:"modTime"`
	LinkTarget string    `json:"linkTarget,omitempty"`
}

// fileOwner is what a written entry inherits: the uid, gid and permission bits of the file it
// replaces or the folder it lands in, so an edit does not hand a file to root.
type fileOwner struct {
	uid, gid int
	mode     int64
}

type listLimits struct {
	maxEntries   int
	maxScanBytes int64
}

var defaultListLimits = listLimits{maxEntries: maxListEntries, maxScanBytes: maxListScanBytes}

type tarListing struct {
	Entries   []FileEntry
	Truncated bool
	owner     fileOwner
}

// errScanBudget stops a listing that has read its whole scan budget.
var errScanBudget = errors.New("volumes: listing scan budget spent")

// budgetReader fails once more than max bytes have been read, so skipping one huge file's body
// inside tar.Reader.Next cannot read past the budget either.
type budgetReader struct {
	r   io.Reader
	n   int64
	max int64
}

func (c *budgetReader) Read(p []byte) (int, error) {
	if c.n >= c.max {
		return 0, errScanBudget
	}
	if rest := c.max - c.n; int64(len(p)) > rest {
		p = p[:rest]
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// safeTarName reports whether name, with any trailing slash dropped, is a relative path with
// no empty, "." or ".." element.
func safeTarName(name string) (string, bool) {
	name = strings.TrimSuffix(name, "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) {
		return "", false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return name, true
}

func entryOf(name string, h *tar.Header) FileEntry {
	e := FileEntry{Name: name, Mode: fmt.Sprintf("%04o", h.Mode&0o7777), ModTime: h.ModTime.UTC()}
	switch h.Typeflag {
	case tar.TypeReg, tar.TypeLink:
		e.Type, e.Size = FileTypeFile, h.Size
	case tar.TypeDir:
		e.Type = FileTypeDir
	case tar.TypeSymlink:
		e.Type, e.LinkTarget = FileTypeSymlink, h.Linkname
	default:
		e.Type = FileTypeOther
	}
	return e
}

// listTar reads the archive Docker returns for a folder whose base name is base and keeps its
// direct children. It stops at maxEntries or once maxScanBytes have been read, and says so.
func listTar(r io.Reader, base string, lim listLimits) (tarListing, error) {
	tr := tar.NewReader(&budgetReader{r: r, max: lim.maxScanBytes})
	out := tarListing{Entries: []FileEntry{}}
	prefix := base + "/"
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, errScanBudget) {
			out.Truncated = true
			break
		}
		if err != nil {
			return out, fmt.Errorf("reading the folder archive: %w", err)
		}
		name, ok := safeTarName(h.Name)
		if !ok {
			continue
		}
		if name == base {
			out.owner = fileOwner{uid: h.Uid, gid: h.Gid, mode: h.Mode & 0o7777}
			continue
		}
		child, found := strings.CutPrefix(name, prefix)
		if !found || strings.Contains(child, "/") {
			continue
		}
		if len(out.Entries) == lim.maxEntries {
			out.Truncated = true
			break
		}
		out.Entries = append(out.Entries, entryOf(child, h))
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if (a.Type == FileTypeDir) != (b.Type == FileTypeDir) {
			return a.Type == FileTypeDir
		}
		return a.Name < b.Name
	})
	return out, nil
}

// readTarFile returns the first entry of a single-file archive when it is the regular file
// base, no larger than maxBytes. Anything else in the archive is never read.
func readTarFile(r io.Reader, base string, maxBytes int64) (*tar.Header, io.Reader, error) {
	tr := tar.NewReader(r)
	h, err := tr.Next()
	if err != nil {
		return nil, nil, fmt.Errorf("reading the file archive: %w", err)
	}
	if h.Name != base || h.Typeflag != tar.TypeReg {
		return nil, nil, errTarUnexpected
	}
	if h.Size > maxBytes {
		return nil, nil, ErrFileTooLarge
	}
	return h, io.LimitReader(tr, h.Size), nil
}

// copyFolderTar re-packs the archive of folder base into dst under the name outBase, keeping
// only entries under base with safe names, and fails with ErrFileTooLarge once the content
// passes maxBytes.
func copyFolderTar(dst io.Writer, src io.Reader, base string, maxBytes int64, outBase string) error {
	rebase := func(name string) string { return outBase + strings.TrimPrefix(name, base) }
	tr := tar.NewReader(src)
	tw := tar.NewWriter(dst)
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("reading the folder archive: %w", err)
		}
		name, ok := safeTarName(h.Name)
		if !ok || (name != base && !strings.HasPrefix(name, base+"/")) {
			continue
		}
		out := &tar.Header{Name: rebase(name), Mode: h.Mode & 0o7777, ModTime: h.ModTime, Uid: h.Uid, Gid: h.Gid, Format: tar.FormatPAX}
		switch h.Typeflag {
		case tar.TypeDir:
			out.Typeflag, out.Name = tar.TypeDir, rebase(name)+"/"
		case tar.TypeReg:
			out.Typeflag, out.Size = tar.TypeReg, h.Size
		case tar.TypeSymlink:
			out.Typeflag, out.Linkname = tar.TypeSymlink, h.Linkname
		case tar.TypeLink:
			target, ok := safeTarName(h.Linkname)
			if !ok || !strings.HasPrefix(target, base+"/") {
				continue
			}
			out.Typeflag, out.Linkname = tar.TypeLink, rebase(target)
		default:
			continue
		}
		total += out.Size
		if total > maxBytes {
			return ErrFileTooLarge
		}
		if err := tw.WriteHeader(out); err != nil {
			return fmt.Errorf("writing the folder archive: %w", err)
		}
		if out.Size > 0 {
			if _, err := io.CopyN(tw, tr, out.Size); err != nil {
				return fmt.Errorf("copying %s: %w", name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("closing the folder archive: %w", err)
	}
	return nil
}

// writeFileTar writes a one-entry archive: name, a single path element, holding exactly size
// bytes of body. Building the archive here is what keeps an upload from naming a path outside
// the folder it targets.
func writeFileTar(w io.Writer, name string, owner fileOwner, body io.Reader, size int64) error {
	if err := validName(name); err != nil {
		return err
	}
	// owner.mode is used as given: 0000 is a real mode the replaced file had, not "unset".
	tw := tar.NewWriter(w)
	h := &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: owner.mode, Size: size, Uid: owner.uid, Gid: owner.gid, ModTime: time.Now(), Format: tar.FormatPAX}
	if err := tw.WriteHeader(h); err != nil {
		return fmt.Errorf("writing the archive header: %w", err)
	}
	if _, err := io.CopyN(tw, body, size); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	return tw.Close()
}

// writeDirTar writes a one-entry archive holding the empty folder name.
func writeDirTar(w io.Writer, name string, owner fileOwner) error {
	if err := validName(name); err != nil {
		return err
	}
	tw := tar.NewWriter(w)
	h := &tar.Header{Name: name + "/", Typeflag: tar.TypeDir, Mode: int64(fs.ModePerm & 0o755), Uid: owner.uid, Gid: owner.gid, ModTime: time.Now(), Format: tar.FormatPAX}
	if err := tw.WriteHeader(h); err != nil {
		return fmt.Errorf("writing the archive header: %w", err)
	}
	return tw.Close()
}
