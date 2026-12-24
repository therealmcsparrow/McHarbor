// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// errGrypeSBOMTooLarge is returned when Grype writes more than the host accepts.
var errGrypeSBOMTooLarge = errors.New("grype SBOM exceeds the size limit")

// grypeSBOMFormats is what this adapter declares. Grype renders the package
// catalogue it builds as CycloneDX (`-o cyclonedx-json`, components plus the
// matched vulnerabilities); it has no SPDX output, which takes Syft, and Syft
// is not shipped with this plugin.
var grypeSBOMFormats = []string{plugin.SBOMFormatCycloneDX}

// GenerateSBOM implements plugin.SBOMGenerator with `grype -o cyclonedx-json`.
func (c *grypeClient) GenerateSBOM(ctx context.Context, config map[string]string, imageRef, format string) ([]byte, error) {
	if format != plugin.SBOMFormatCycloneDX {
		return nil, fmt.Errorf("grype cannot produce SBOM format %q", format)
	}
	path := c.bin.path()
	if path == "" {
		return nil, errors.New(c.bin.missing())
	}
	// The reference is its own argv element, as in Scan, never shell text.
	args := []string{imageRef, "-o", "cyclonedx-json"}
	if scope := strings.TrimSpace(config["scope"]); scope != "" {
		args = append(args, "--scope", scope)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(runCtx, path, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &cappedBuffer{buf: &stderr, room: 4096}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("opening grype output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting grype: %w", err)
	}
	doc, readErr := io.ReadAll(io.LimitReader(stdout, plugin.MaxSBOMBytes+1))
	if len(doc) > plugin.MaxSBOMBytes {
		cancel()
		if err := cmd.Wait(); err != nil {
			return nil, fmt.Errorf("%w (grype was stopped)", errGrypeSBOMTooLarge)
		}
		return nil, errGrypeSBOMTooLarge
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, fmt.Errorf("reading grype output: %w", readErr)
	}
	// Grype exits non-zero on a fail-on threshold while still writing a full
	// document, so a non-empty stdout wins over the exit code, as in Scan.
	if waitErr != nil && len(bytes.TrimSpace(doc)) == 0 {
		return nil, fmt.Errorf("grype exited with an error: %s", firstLine(stderr.String()))
	}
	return doc, nil
}

// cappedBuffer keeps the first room bytes of stderr and drops the rest
// without failing, so Grype's progress output cannot grow without bound.
type cappedBuffer struct {
	buf  *bytes.Buffer
	room int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if c.room > 0 {
		k := min(len(p), c.room)
		c.buf.Write(p[:k])
		c.room -= k
	}
	return len(p), nil
}

// Compile-time check that the SBOM contract is satisfied.
var _ plugin.SBOMGenerator = (*grypeClient)(nil)
