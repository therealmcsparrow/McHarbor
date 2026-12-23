// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/compute/storage"
)

const gib = int64(1) << 30

func room(byDir map[string]int64) func(string) (int64, error) {
	return func(dir string) (int64, error) {
		if free, ok := byDir[dir]; ok {
			return free, nil
		}
		return 0, errors.New("not mounted")
	}
}

// TestImportIsStagedOnTheDiskWithRoom is the reported case: a small system disk beside a pool with
// hundreds of gigabytes free.
func TestImportIsStagedOnTheDiskWithRoom(t *testing.T) {
	roots := []string{"/var/lib/mcharbor/compute/imports", "/mcharbor/compute/.mcharbor-imports", "/gone/.mcharbor-imports"}
	free := map[string]int64{"/var/lib/mcharbor/compute": 8 * gib, "/mcharbor/compute": 340 * gib}
	if got := pickImportRoot(roots, room(free)); got != roots[1] {
		t.Errorf("staged in %s, want the pool", got)
	}
	free["/mcharbor/compute"] = 2 * gib
	if got := pickImportRoot(roots, room(free)); got != roots[0] {
		t.Errorf("staged in %s, want the roomier compute root", got)
	}
	if got := pickImportRoot(roots, room(nil)); got != roots[0] {
		t.Errorf("with nothing measurable: %s, want the compute root", got)
	}
}

func TestRequireRoomNamesTheDisk(t *testing.T) {
	free := room(map[string]int64{"/pool": 5 * gib})
	if err := requireRoom("/pool", 5*gib, free); err != nil {
		t.Errorf("a file that just fits was refused: %v", err)
	}
	err := requireRoom("/pool", 33*gib, free)
	if err == nil || !strings.Contains(err.Error(), "/pool") {
		t.Fatalf("err = %v; want a refusal that names /pool", err)
	}
	if err := requireRoom("/unknown", 33*gib, free); err != nil {
		t.Errorf("an unmeasurable disk refused the import: %v", err)
	}
	if got := stagedDisk("/pool/.mcharbor-imports/i1/disk.vhdx"); got != "/pool" {
		t.Errorf("stagedDisk = %s, want /pool", got)
	}
	full := explainFullDisk("/pool", fmt.Errorf("writing: %w", unix.ENOSPC))
	if !strings.Contains(full.Error(), "/pool is full") || strings.Contains(full.Error(), "no space left") {
		t.Errorf("full disk reads as %q", full)
	}
	if other := errors.New("reset"); !errors.Is(explainFullDisk("/pool", other), other) || explainFullDisk("/pool", nil) != nil {
		t.Error("an unrelated error was rewritten")
	}
}

func TestConvertedSizeCountsWhatTheSourceHolds(t *testing.T) {
	disks := []VMImportDisk{{VirtualSize: 127 * gib, ActualSize: 33 * gib}, {VirtualSize: 10 * gib}}
	if got := convertedSize(disks); got != 43*gib {
		t.Errorf("convertedSize = %d GiB, want 43", got/gib)
	}
}

// TestStagedImportInAPoolIsFoundAndCleared walks one import through a real pool folder: found by its
// id, not listed or counted as a volume, and gone with its folder afterwards.
func TestStagedImportInAPoolIsFoundAndCleared(t *testing.T) {
	pool := filepath.Join(t.TempDir(), "pool")
	registry := &poolRegistry{state: poolRegistryState{Armed: true, Pools: map[string]poolRegistryEntry{
		"p1": {Backend: storage.BackendDir, Target: pool},
		"p2": {Backend: storage.BackendDir, Target: pool},
		"p3": {Backend: storage.BackendZFS, Target: "tank/vms"},
	}}}
	if got := registry.pathTargets(); len(got) != 1 || got[0] != pool {
		t.Fatalf("pathTargets = %v, want only %s", got, pool)
	}
	rt := &computeRuntime{poolRegistry: registry, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	file := filepath.Join(pool, storage.StagingDirName, "imp1", "disk.vhdx")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := rt.stagedImportPath("imp1"); err != nil || got != file {
		t.Fatalf("stagedImportPath = %q, %v; want %q", got, err, file)
	}
	if !withinAnyRoot(file, rt.importRoots()...) {
		t.Error("the staged file is outside the folders an import may be read from")
	}
	if withinAnyRoot(filepath.Join(pool, "vm-1", "disk.qcow2"), rt.importRoots()...) {
		t.Error("another guest's disk can be read as an import source")
	}
	if err := rt.removeImport("imp1"); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(pool); err != nil || len(left) != 0 {
		t.Errorf("left behind in the pool: %v, %v", left, err)
	}
}
