// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// helperPurpose labels the importer's helpers, so the janitor can find a leftover one.
const helperPurpose = "importer"

// folderSource reads Dockge or Arcane stacks folders on one environment.
type folderSource struct {
	kind   string
	docker func(ctx context.Context, envID string) (DockerAPI, error)
	reader func(d DockerAPI) FolderReader
}

// Scan detects the tool (unless the operator gave the folder directly), reads every stacks
// folder and measures the relative binds the review asks about.
func (s folderSource) Scan(ctx context.Context, in ScanInput) (*Staged, error) {
	d, err := s.docker(ctx, in.EnvironmentID)
	if err != nil {
		return nil, err
	}
	out := &Staged{Kind: s.kind, SourceEnvironmentID: in.EnvironmentID}
	roots := in.Roots
	depth := 1
	if s.kind == SourceArcane {
		depth = defaultArcaneDepth
	}
	if !in.HostFolder {
		det, err := detectTool(ctx, d, s.kind)
		if err != nil {
			return nil, err
		}
		if !det.Found {
			return nil, ErrToolNotFound
		}
		if det.Unsupported != "" {
			return nil, fmt.Errorf("%w: %s %s", ErrUnsupportedVersion, s.kind, det.Unsupported)
		}
		out.Version = det.Version
		out.ToolRunning = det.Running
		out.Label = det.Container
		depth = det.Depth
		if len(roots) == 0 {
			roots = det.Roots
		}
		if len(det.Roots) == 0 && len(in.Roots) == 0 {
			return nil, fmt.Errorf("%w: the stacks folder of %s is not on a mount", ErrPathRefused, det.Container)
		}
	}
	if out.Version == "" {
		out.Warnings = append(out.Warnings, Finding{Code: "version_unknown", Severity: SeverityWarning})
	}
	if s.kind == SourceArcane && in.Depth > 0 {
		depth = min(in.Depth, maxArcaneScanDepth)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("%w: no folder given", ErrPathRefused)
	}
	if len(roots) > maxRootsPerSource {
		return nil, fmt.Errorf("%w: too many folders", ErrPathRefused)
	}
	if out.Label == "" {
		out.Label = strings.Join(roots, ", ")
	}
	fr := s.reader(d)
	budget := int64(maxSourceBytes)
	for _, r := range roots {
		root, err := checkHostPath(r)
		if err != nil {
			return nil, err
		}
		out.Roots = append(out.Roots, root)
		items, err := scanFolder(ctx, fr, root, folderOpts{Kind: s.kind, ProjectDepth: depth}, &budget)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, items...)
		if len(out.Items) > maxStacks {
			return nil, ErrTooManyStacks
		}
	}
	usage, err := projectUsage(ctx, d)
	if err != nil {
		return nil, err
	}
	for i := range out.Items {
		out.Items[i].Notes = append(out.Items[i].Notes, Finding{Code: "in_use", Severity: SeverityInfo, Detail: strconv.Itoa(usage[out.Items[i].Name])})
	}
	return out, nil
}

// helperFolder reads a host folder through short-lived helpers that bind it read-only: one
// started helper lists it with find (no symlink is followed), and one never-started helper
// serves each file through the archive endpoint, so no file is ever extracted on the host.
type helperFolder struct{ d DockerAPI }

// NewHelperFolder returns the FolderReader for a Docker environment.
func NewHelperFolder(d DockerAPI) FolderReader { return helperFolder{d: d} }

// Walk lists the allow-listed files up to maxDepth and hands fn a per-file reader.
func (h helperFolder) Walk(ctx context.Context, root string, maxDepth int, names []string, fn func([]string, func(string) ([]byte, error)) error) error {
	img, err := helperctr.Resolve(ctx, h.d)
	if err != nil {
		return err
	}
	spec := helperctr.Spec{Purpose: helperPurpose, Image: img, OutputBytes: maxFolderListing,
		Binds: []helperctr.Bind{{Source: root, Target: "/src"}}}
	cmd := []string{"find", "/src", "-maxdepth", strconv.Itoa(maxDepth), "-type", "f", "("}
	for i, n := range names {
		if i > 0 {
			cmd = append(cmd, "-o")
		}
		cmd = append(cmd, "-name", n)
	}
	cmd = append(cmd, ")")
	code, out, err := helperctr.Run(ctx, h.d, spec, cmd)
	if err != nil {
		return fmt.Errorf("listing %s: %w", root, err)
	}
	if code != 0 {
		return fmt.Errorf("%w: %s could not be listed", ErrPathRefused, root)
	}
	if len(out) >= maxFolderListing {
		return ErrTooManyStacks
	}
	list := parseFindOutput(out)
	return helperctr.With(ctx, h.d, spec, func(ctx context.Context, id string) error {
		return fn(list, func(rel string) ([]byte, error) { return h.read(ctx, id, rel) })
	})
}

// parseFindOutput turns find's /src/... lines into sorted relative names.
func parseFindOutput(out string) []string {
	var list []string
	for _, line := range strings.Split(out, "\n") {
		rel, ok := strings.CutPrefix(strings.TrimSpace(line), "/src/")
		if ok && safeRelName(rel) {
			list = append(list, rel)
		}
	}
	sort.Strings(list)
	return list
}

// read fetches one file from the helper as a one-entry archive, capped at the per-file limit.
func (h helperFolder) read(ctx context.Context, id, rel string) ([]byte, error) {
	if !safeRelName(rel) {
		return nil, fmt.Errorf("%w: %q", ErrPathRefused, rel)
	}
	callCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := h.d.CopyFromContainer(callCtx, id, client.CopyFromContainerOptions{SourcePath: "/src/" + rel})
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", rel, err)
	}
	defer func() { closeutil.Report(res.Content.Close(), "importer archive read") }()
	var got []byte
	var found bool
	err = walkTar(callCtx, io.LimitReader(res.Content, maxStackFileBytes+64<<10), tarLimits{MaxEntries: 4, MaxTotal: maxStackFileBytes},
		func(string) (int64, bool) { return maxStackFileBytes, true },
		func(_ string, body io.Reader, _ int64) error {
			var buf bytes.Buffer
			if _, err := io.Copy(&buf, body); err != nil {
				return err
			}
			got, found = buf.Bytes(), true
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", rel, err)
	}
	if !found {
		return nil, fmt.Errorf("%w: %s is not a regular file", ErrPathRefused, rel)
	}
	return got, nil
}

// Sizes measures folders with du under a 20 s limit; a folder it cannot measure is left out.
func (h helperFolder) Sizes(ctx context.Context, paths []string) map[string]int64 {
	out := map[string]int64{}
	if len(paths) == 0 {
		return out
	}
	img, err := helperctr.Resolve(ctx, h.d)
	if err != nil {
		return out
	}
	const batch = 16
	for start := 0; start < len(paths); start += batch {
		chunk := paths[start:min(start+batch, len(paths))]
		spec := helperctr.Spec{Purpose: helperPurpose, Image: img, OutputBytes: 64 << 10}
		cmd := []string{"timeout", "20", "du", "-sk"}
		targets := map[string]string{}
		for i, p := range chunk {
			clean, err := checkHostPath(p)
			if err != nil {
				continue
			}
			t := "/m" + strconv.Itoa(i)
			spec.Binds = append(spec.Binds, helperctr.Bind{Source: clean, Target: t})
			targets[t] = p
			cmd = append(cmd, t)
		}
		if len(targets) == 0 {
			continue
		}
		_, text, err := helperctr.Run(ctx, h.d, spec, cmd)
		if err != nil {
			continue
		}
		for t, kib := range parseDu(text) {
			if p, ok := targets[t]; ok {
				out[p] = kib
			}
		}
	}
	return out
}

// parseDu reads "<KiB>\t<path>" lines.
func parseDu(text string) map[string]int64 {
	out := map[string]int64{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		if n, err := strconv.ParseInt(f[0], 10, 64); err == nil {
			out[f[1]] = n
		}
	}
	return out
}
