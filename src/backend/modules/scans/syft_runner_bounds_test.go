// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	dockerclient "github.com/moby/moby/client"
)

// TestSyftRunnerIsBoundedAndReadOnly: the runner gets a memory and pids ceiling and a
// read-only root filesystem; it writes only to its own volume (archive, output, TMPDIR) and a
// small /tmp tmpfs, the archive is copied into that volume, and the volume goes with it.
func TestSyftRunnerIsBoundedAndReadOnly(t *testing.T) {
	f := &fakeSyftDocker{haveSyft: true, saved: []byte("IMAGE-ARCHIVE"), sbom: []byte(syftSPDXFixture)}
	if _, err := testRunner(t).run(context.Background(), f, "app:1"); err != nil {
		t.Fatalf("run: %v", err)
	}
	hc, cfg := f.created.HostConfig, f.created.Config
	if !hc.ReadonlyRootfs {
		t.Fatal("the syft root filesystem must be read-only")
	}
	if hc.Memory <= 0 || hc.Memory != syftMemoryLimit || hc.PidsLimit == nil || *hc.PidsLimit <= 0 || *hc.PidsLimit != syftPidsLimit {
		t.Fatalf("resources %+v, want memory %d and pids %d", hc.Resources, syftMemoryLimit, syftPidsLimit)
	}
	if _, ok := hc.Tmpfs["/tmp"]; !ok {
		t.Fatalf("tmpfs %v, want /tmp", hc.Tmpfs)
	}
	if _, ok := cfg.Volumes[syftWorkDir]; !ok {
		t.Fatalf("volumes %v, want an anonymous volume at %s", cfg.Volumes, syftWorkDir)
	}
	if !slices.Contains(cfg.Env, "TMPDIR="+syftWorkDir+"/tmp") {
		t.Fatalf("env %v, want TMPDIR inside the work volume", cfg.Env)
	}
	if _, ok := f.copiedIn[syftWorkDir+"/image.tar"]; !ok {
		t.Fatalf("copied %v, want the archive inside the work volume", f.copiedIn)
	}
	if _, ok := f.copiedIn[syftWorkDir+"/tmp"]; !ok {
		t.Fatalf("copied %v, want the TMPDIR directory created", f.copiedIn)
	}
	if !f.rmVolumes {
		t.Fatal("removing the runner must remove its anonymous volume too")
	}
}

// TestSyftRunnerLeavesNoArchiveBehind: the temporary image archive is removed whether the
// run succeeds, Syft fails, or the archive is refused as too large.
func TestSyftRunnerLeavesNoArchiveBehind(t *testing.T) {
	for name, tc := range map[string]struct {
		f   *fakeSyftDocker
		max int64
	}{
		"success":   {&fakeSyftDocker{haveSyft: true, saved: []byte("IMAGE"), sbom: []byte(syftSPDXFixture)}, 0},
		"syft fail": {&fakeSyftDocker{haveSyft: true, saved: []byte("IMAGE"), exitCode: 1, stderr: "boom"}, 0},
		"too large": {&fakeSyftDocker{haveSyft: true, saved: []byte("too large")}, 4},
	} {
		r := testRunner(t)
		if tc.max > 0 {
			r.maxArchive = tc.max
		}
		if _, err := r.run(context.Background(), tc.f, "app:1"); (err == nil) != (name == "success") {
			t.Fatalf("%s: run err = %v", name, err)
		}
		left, err := os.ReadDir(r.tempDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(left) != 0 {
			t.Fatalf("%s: left %d files behind in the temp directory", name, len(left))
		}
	}
}

// fakeSweepDocker lists labelled runner containers and records which were removed.
type fakeSweepDocker struct {
	items   []container.Summary
	filters dockerclient.Filters
	removed []string
	volumes bool
}

func (f *fakeSweepDocker) ContainerList(_ context.Context, o dockerclient.ContainerListOptions) (dockerclient.ContainerListResult, error) {
	f.filters = o.Filters
	return dockerclient.ContainerListResult{Items: f.items}, nil
}

func (f *fakeSweepDocker) ContainerRemove(_ context.Context, id string, o dockerclient.ContainerRemoveOptions) (dockerclient.ContainerRemoveResult, error) {
	f.removed = append(f.removed, id)
	f.volumes = o.RemoveVolumes && o.Force
	return dockerclient.ContainerRemoveResult{}, nil
}

// TestSweepSyftLeftovers: at startup the archives a crashed run left are deleted (and only
// those), and on a daemon only the labelled runners older than a whole run are removed, so
// another node's run in progress is left alone.
func TestSweepSyftLeftovers(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"mcharbor-syft-123.tar", "mcharbor-syft-456.tar", "keep.tar", "mcharbor-other.tar"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if n := sweepSyftArchives(dir); n != 2 {
		t.Fatalf("removed %d archives, want 2", n)
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 {
		t.Fatalf("left %v, want keep.tar and mcharbor-other.tar", left)
	}

	now := time.Now()
	d := &fakeSweepDocker{items: []container.Summary{
		{ID: "old", Created: now.Add(-2 * defaultSyftTimeout).Unix()},
		{ID: "running-elsewhere", Created: now.Add(-time.Minute).Unix()},
	}}
	if n, err := sweepSyftContainers(context.Background(), d, now, defaultSyftTimeout); err != nil || n != 1 {
		t.Fatalf("swept %d, %v; want 1", n, err)
	}
	if !slices.Equal(d.removed, []string{"old"}) || !d.volumes {
		t.Fatalf("removed %v (volumes %v), want only the stale runner with its volume", d.removed, d.volumes)
	}
	if got := d.filters["label"]; len(got) != 1 || !got[syftRunnerLabel+"=true"] {
		t.Fatalf("listed with filters %v, want the runner label only", d.filters)
	}
}
