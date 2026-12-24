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

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// trivySBOMFormats are the formats GenerateSBOM accepts, mapped to the
// value Trivy's --format flag takes for each. Trivy writes CycloneDX as
// JSON under the bare "cyclonedx" name.
var trivySBOMFormats = map[string]string{
	plugin.SBOMFormatCycloneDX: "cyclonedx",
	plugin.SBOMFormatSPDX:      "spdx-json",
}

// errSBOMTooLarge is returned when Trivy writes more than the host accepts.
var errSBOMTooLarge = errors.New("trivy SBOM exceeds the size limit")

// GenerateSBOM implements plugin.SBOMGenerator with `trivy image --format`.
//
// Stdout is read through a limit one byte past MaxSBOMBytes, so an
// oversized document is refused without first being held in memory whole.
func (c *trivyClient) GenerateSBOM(ctx context.Context, config map[string]string, imageRef, format string) ([]byte, error) {
	trivyFormat, ok := trivySBOMFormats[format]
	if !ok {
		return nil, fmt.Errorf("trivy cannot produce SBOM format %q", format)
	}
	path := c.bin.path()
	if path == "" {
		return nil, errors.New(c.bin.missing())
	}
	args := []string{"image", "--format", trivyFormat, "--quiet"}
	if isTrue(config["insecure_registry"]) {
		args = append(args, "--insecure")
	}
	// As in Scan: the reference is its own argv element, never shell text.
	args = append(args, imageRef)

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(runCtx, path, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("opening trivy output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting trivy: %w", err)
	}
	doc, readErr := io.ReadAll(io.LimitReader(stdout, plugin.MaxSBOMBytes+1))
	if len(doc) > plugin.MaxSBOMBytes {
		// Cancelling kills Trivy now; waiting for it to finish would mean
		// draining the rest of a document already known to be refused.
		cancel()
		if err := cmd.Wait(); err != nil {
			return nil, fmt.Errorf("%w (trivy was stopped)", errSBOMTooLarge)
		}
		return nil, errSBOMTooLarge
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, fmt.Errorf("reading trivy output: %w", readErr)
	}
	if waitErr != nil {
		// First stderr line only, for the reason Scan gives: the full
		// stderr can carry a registry URL with an embedded credential.
		return nil, fmt.Errorf("trivy exited with an error: %s", firstLine(stderr.String()))
	}
	return doc, nil
}

// limitedWriter keeps at most n bytes and discards the rest without
// failing the write, so a chatty stderr cannot block or bloat the process.
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		if _, err := l.w.Write(p[:k]); err != nil {
			return 0, err
		}
		l.n -= k
	}
	return len(p), nil
}

// Compile-time check that the SBOM contract is satisfied.
var _ plugin.SBOMGenerator = (*trivyClient)(nil)
