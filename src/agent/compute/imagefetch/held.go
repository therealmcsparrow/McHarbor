// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package imagefetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// Reasons an image is held for the operator instead of installed or thrown away.
const (
	// HoldChecksumMissing: a checksum is published but could not be read for this image.
	HoldChecksumMissing = "checksum_missing"
	// HoldChecksumMismatch: the download does not match the published checksum.
	HoldChecksumMismatch = "checksum_mismatch"
)

// errNoUsableChecksum marks a published checksum file that is unreachable or does not list
// the image. A failed signature is never this: it stays a refusal.
var errNoUsableChecksum = errors.New("imagefetch: the published checksum could not be used")

// HeldError says an image has no valid checksum and waits for the operator's choice.
type HeldError struct {
	Reason   string
	Expected string
	Actual   string
	Size     int64
	cause    error
}

// Error describes the hold in the words of its cause.
func (e *HeldError) Error() string { return e.cause.Error() }

// Unwrap exposes the cause, so errors.Is still finds ErrChecksumMismatch.
func (e *HeldError) Unwrap() error { return e.cause }

// Files the fetcher keeps beside the images; the leading dot keeps them out of List.
const (
	heldPrefix       = ".held-"
	unverifiedPrefix = ".unverified-"
	// heldMaxAge is how long a mismatching download waits for an answer.
	heldMaxAge = 7 * 24 * time.Hour
)

func (f *Fetcher) heldPath(imageID string) string {
	return filepath.Join(f.Root(), heldPrefix+imageID)
}

func (f *Fetcher) unverifiedPath(imageID string) string {
	return filepath.Join(f.Root(), unverifiedPrefix+imageID)
}

// hold keeps a mismatching download so accepting it needs no second transfer.
func (f *Fetcher) hold(tmpName string, req Request, expected, actual string, size int64) error {
	cause := fmt.Errorf("%w: %s expected %s, got %s", ErrChecksumMismatch, req.SourceURL, expected, actual)
	if err := os.Rename(tmpName, f.heldPath(req.ImageID)); err != nil {
		return fmt.Errorf("%w; keeping it for a decision failed: %w", cause, err)
	}
	return &HeldError{Reason: HoldChecksumMismatch, Expected: expected, Actual: actual, Size: size, cause: cause}
}

// takeHeld hands back the held download as a temporary file when the operator accepted
// exactly these bytes, and drops it otherwise.
func (f *Fetcher) takeHeld(ctx context.Context, req Request, algo string, tmp *os.File) (string, int64, bool) {
	held := f.heldPath(req.ImageID)
	info, err := os.Stat(held)
	if err != nil {
		return "", 0, false
	}
	if !req.accepted() {
		errlog.Log(os.Remove(held))
		return "", 0, false
	}
	sum, err := hashFile(ctx, held, algo)
	if err != nil || !strings.EqualFold(sum, req.Checksum) {
		errlog.Log(os.Remove(held))
		return "", 0, false
	}
	// Closed first: the held file takes the temporary file's name.
	if err := tmp.Close(); err != nil {
		errlog.Log(err)
		return "", 0, false
	}
	if err := os.Rename(held, tmp.Name()); err != nil {
		errlog.Log(err)
		return "", 0, false
	}
	return sum, info.Size(), true
}

// accepted reports whether the operator chose to keep these exact bytes without a valid
// published checksum: the digest is then their choice, not proof.
func (r Request) accepted() bool { return r.AllowUnverified && r.Checksum != "" }

// markVerified records whether an installed image was checked, so a later listing does not
// call an accepted image verified.
func (f *Fetcher) markVerified(imageID string, verified bool) error {
	marker := f.unverifiedPath(imageID)
	if verified {
		if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("imagefetch: clear %s: %w", marker, err)
		}
		return nil
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		return fmt.Errorf("imagefetch: record %s as unverified: %w", imageID, err)
	}
	return nil
}

func (f *Fetcher) isVerified(imageID string) bool {
	_, err := os.Stat(f.unverifiedPath(imageID))
	return os.IsNotExist(err)
}

// sweepHeld drops held downloads nobody decided about in time.
func (f *Fetcher) sweepHeld(now time.Time) {
	matches, err := filepath.Glob(filepath.Join(f.Root(), heldPrefix+"*"))
	if err != nil {
		return
	}
	for _, held := range matches {
		if info, err := os.Stat(held); err == nil && now.Sub(info.ModTime()) > heldMaxAge {
			errlog.Log(os.Remove(held))
		}
	}
}

func hashFile(ctx context.Context, name, algo string) (string, error) {
	hasher, err := newHasher(algo)
	if err != nil {
		return "", err
	}
	file, err := os.Open(name) //nolint:gosec // name is this fetcher's own held file
	if err != nil {
		return "", fmt.Errorf("imagefetch: open %s: %w", name, err)
	}
	defer errlog.Close(file)
	if _, err := copyWithProgress(ctx, io.Discard, file, hasher, "", 0, nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hasher.Sum(nil)), nil
}
