// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// Caps every source is read under. A source is hostile: a backup upload, a folder a container
// can write, or a remote Portainer, so every read is bounded before it starts.
const (
	maxStacks           = 500
	maxStackFileBytes   = 1 << 20
	maxSourceBytes      = 64 << 20
	maxUploadBytes      = 256 << 20
	maxUncompressed     = 1 << 30
	maxDatabaseBytes    = 512 << 20
	maxArchiveEntries   = 50_000
	scanDeadline        = 30 * time.Second
	uploadReadDeadline  = 10 * time.Minute
	portainerCallLimit  = 30 * time.Second
	portainerBodyLimit  = 64 << 20
	portainerRedirects  = 2
	sessionLifetime     = 24 * time.Hour
	uploadLeftoverAge   = time.Hour
	maxFolderListing    = 256 << 10
	maxArcaneScanDepth  = 5
	defaultArcaneDepth  = 1
	maxRootsPerSource   = 8
	maxItemsPerResponse = 1000
)

// tarLimits bounds one archive walk: how many entries, and how many uncompressed bytes in all.
type tarLimits struct {
	MaxEntries int
	MaxTotal   int64
}

// defaultBackupLimits are the design's backup caps: 50k entries, 1 GiB uncompressed.
func defaultBackupLimits() tarLimits {
	return tarLimits{MaxEntries: maxArchiveEntries, MaxTotal: maxUncompressed}
}

// tarRule decides whether a cleaned entry name is kept and how large it may be.
type tarRule func(name string) (maxBytes int64, keep bool)

// cleanTarName turns an entry name into a relative, slash-separated name inside the archive, or
// "" when it cannot be one: a backslash, a NUL, or any ".." component. A climbing name is dropped
// rather than clamped, because no honest backup writes one.
func cleanTarName(name string) string {
	if name == "" || strings.ContainsAny(name, "\\\x00") {
		return ""
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return ""
		}
	}
	cleaned := path.Clean("/" + name)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if !safeRelName(cleaned) {
		return ""
	}
	return cleaned
}

// safeRelName reports whether name is a non-empty relative path with no ".." component.
func safeRelName(name string) bool {
	if name == "" || name == "." || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || part == "" {
			return false
		}
	}
	return true
}

// countingReader stops the stream once more than limit bytes have come through, which is what
// turns a decompression bomb into ErrArchiveTooLarge instead of a full disk or memory.
type countingReader struct {
	r     io.Reader
	n     int64
	limit int64
}

// Read passes bytes through until the limit is crossed.
func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > c.limit {
		return n, ErrArchiveTooLarge
	}
	return n, err
}

// walkTar reads an archive as a stream and never writes it to disk. Only regular files whose
// cleaned names the rule keeps reach fn, each bounded by the rule's size; links, devices and
// directories are skipped. The entry count, the cumulative size and ctx each stop the walk.
func walkTar(ctx context.Context, r io.Reader, lim tarLimits, rule tarRule, fn func(name string, body io.Reader, size int64) error) error {
	counted := &countingReader{r: r, limit: lim.MaxTotal + 64<<10}
	tr := tar.NewReader(counted)
	var total int64
	for entries := 0; ; entries++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%w: %w", ErrScanTimeout, err)
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return classifyStreamError(err)
		}
		if entries >= lim.MaxEntries {
			return ErrArchiveTooManyEntries
		}
		if hdr.Size < 0 {
			return ErrArchiveCorrupt
		}
		total += hdr.Size
		if total > lim.MaxTotal {
			return ErrArchiveTooLarge
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := cleanTarName(hdr.Name)
		if name == "" {
			continue
		}
		maxBytes, keep := rule(name)
		if !keep {
			continue
		}
		if hdr.Size > maxBytes {
			return fmt.Errorf("%w: %s", ErrEntryTooLarge, name)
		}
		if err := fn(name, io.LimitReader(tr, hdr.Size), hdr.Size); err != nil {
			return classifyStreamError(err)
		}
	}
}

// classifyStreamError keeps a typed error typed and turns a cut-off or garbled stream into
// ErrArchiveCorrupt.
func classifyStreamError(err error) error {
	for _, typed := range []error{ErrArchiveTooLarge, ErrArchiveTooManyEntries, ErrEntryTooLarge, ErrScanTimeout,
		ErrWrongPassword, ErrUploadTooLarge, ErrSourceTooLarge, context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, typed) {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				return fmt.Errorf("%w: %w", ErrScanTimeout, err)
			}
			return err
		}
	}
	return fmt.Errorf("%w: %w", ErrArchiveCorrupt, err)
}
