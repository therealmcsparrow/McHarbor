// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

func (f *keepFixture) purge(t *testing.T, path string, plan bool) (*ComputePurge, error) {
	t.Helper()
	return f.rt.purge(context.Background(), f.a, WSMessage{Type: MsgComputePurgeRequest, ID: "p1",
		Compute: &ComputePayload{EnvID: "env-1", Purge: &ComputePurge{Path: path, Plan: plan}}})
}

// keptVM copies a guest folder and a loose image out of f.old with the source kept.
func keptVM(t *testing.T) *keepFixture {
	t.Helper()
	requireRoot(t)
	f := newKeepFixture(t)
	f.write(t, filepath.Join(f.old, "g1", "args.json"), `{"disk":"x"}`, 0o600)
	f.write(t, filepath.Join(f.old, "g1", "disk-0.raw"), "disk", 0o600)
	f.write(t, filepath.Join(f.old, "loose.iso"), "iso", 0o644)
	f.keepVM(t)
	return f
}

func wantRefusal(t *testing.T, out *ComputePurge, err error, code string) {
	t.Helper()
	if err == nil || out == nil || out.Refusal != code {
		t.Fatalf("want refusal %q, got out=%+v err=%v", code, out, err)
	}
}

func TestComputePurgePlanRemovesNothing(t *testing.T) {
	f := keptVM(t)
	out, err := f.purge(t, f.old, true)
	if err != nil {
		t.Fatalf("plan: %v (%+v)", err, out)
	}
	if out.Completed || out.Removed != 0 || out.Entries == 0 || len(out.Items) != 2 {
		t.Fatalf("plan reply = %+v", out)
	}
	if readFile(t, filepath.Join(f.old, "g1", "disk-0.raw")) != "disk" {
		t.Fatal("a plan removed the source")
	}
}

func TestComputePurgeRemovesOnlyWhatTheMoveRecorded(t *testing.T) {
	f := keptVM(t)
	// Written after the move: not in the record, so it must survive the purge.
	f.write(t, filepath.Join(f.old, "later.txt"), "later", 0o600)

	out, err := f.purge(t, f.old, false)
	if err != nil {
		t.Fatalf("purge: %v (%+v)", err, out)
	}
	if !out.Completed || out.Removed == 0 {
		t.Fatalf("purge reply = %+v", out)
	}
	for _, gone := range []string{filepath.Join(f.old, "g1"), filepath.Join(f.old, "loose.iso")} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s survived the purge: %v", gone, err)
		}
	}
	if readFile(t, filepath.Join(f.old, "later.txt")) != "later" {
		t.Fatal("the purge removed a file the move never recorded")
	}
	if readFile(t, filepath.Join(f.new, "g1", "disk-0.raw")) != "disk" {
		t.Fatal("the purge touched the copy")
	}
	rec, ok, err := newKeepStore(f.a.cfg.DataDir).load(f.old)
	if err != nil || !ok || rec.Phase != keepPhasePurged {
		t.Fatalf("journal after purge = %+v ok=%v err=%v", rec, ok, err)
	}
	again, err := f.purge(t, f.old, false)
	if err != nil || !again.Completed {
		t.Fatalf("a repeated purge is not idempotent: %+v %v", again, err)
	}
}

func TestComputePurgeRemovesAnEmptiedLocationFolder(t *testing.T) {
	f := keptVM(t)
	if _, err := f.purge(t, f.old, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.old); !os.IsNotExist(err) {
		t.Fatalf("the emptied old location stayed: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(f.old)); err != nil {
		t.Fatalf("the purge went above the old location: %v", err)
	}
}

func TestComputePurgeRefusesAnUnknownLocation(t *testing.T) {
	f := newKeepFixture(t)
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeNotKept)
	if _, err := os.Stat(f.old); err != nil {
		t.Fatal(err)
	}
}

func TestComputePurgeRefusesAChangedOldCopy(t *testing.T) {
	f := keptVM(t)
	f.write(t, filepath.Join(f.old, "g1", "disk-0.raw"), "written after the move", 0o600)
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, dataRootCodeOldCopyChanged)
	if readFile(t, filepath.Join(f.old, "g1", "disk-0.raw")) != "written after the move" {
		t.Fatal("a changed old copy was removed")
	}
	if readFile(t, filepath.Join(f.old, "loose.iso")) != "iso" {
		t.Fatal("an unchanged item went although another changed")
	}
}

func TestComputePurgeRefusesASymlinkSwappedIn(t *testing.T) {
	f := keptVM(t)
	outside := filepath.Join(f.base, "outside")
	f.write(t, filepath.Join(outside, "precious"), "keep me", 0o600)
	if err := os.RemoveAll(filepath.Join(f.old, "g1")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.old, "g1")); err != nil {
		t.Fatal(err)
	}
	out, err := f.purge(t, f.old, false)
	if err == nil || out == nil || out.Refusal == "" {
		t.Fatalf("a symlinked item was not refused: %+v %v", out, err)
	}
	if readFile(t, filepath.Join(outside, "precious")) != "keep me" {
		t.Fatal("the purge followed a symlink out of the old location")
	}
}

func TestComputePurgeRefusesTheCurrentLocation(t *testing.T) {
	f := keptVM(t)
	vm.SetRuntimeRoot(f.old)
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeOverlapsCurrent)

	vm.SetRuntimeRoot(filepath.Join(f.old, "g1"))
	out, err = f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeOverlapsCurrent)
	if _, err := os.Stat(filepath.Join(f.old, "g1", "args.json")); err != nil {
		t.Fatal(err)
	}
}

func TestComputePurgeRefusesWhileAGuestConfigNamesIt(t *testing.T) {
	f := keptVM(t)
	// The copied args.json still names the old disk until the guest is started again.
	f.write(t, filepath.Join(f.new, "g1", "args.json"), `{"disk":"`+filepath.Join(f.old, "g1", "disk-0.raw")+`"}`, 0o600)
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeReferenced)
	if !strings.Contains(strings.Join(out.Detail, " "), "args.json") {
		t.Fatalf("detail does not name the config: %v", out.Detail)
	}
	if readFile(t, filepath.Join(f.old, "g1", "disk-0.raw")) != "disk" {
		t.Fatal("a referenced location was removed")
	}
}

func TestComputePurgeRefusesWhileAPoolTargetIsInside(t *testing.T) {
	f := keptVM(t)
	reg, err := newPoolRegistry(filepath.Join(f.base, "reg"))
	if err != nil {
		t.Fatal(err)
	}
	reg.validate = func(string, string) error { return nil }
	reg.state.Pools["p1"] = poolRegistryEntry{Backend: "dir", Target: filepath.Join(f.old, "g1")}
	f.rt.poolRegistry = reg
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeReferenced)
}

func TestComputePurgeRefusesWhileAFileIsOpen(t *testing.T) {
	f := keptVM(t)
	fh, err := os.Open(filepath.Join(f.old, "g1", "disk-0.raw"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := fh.Close(); err != nil {
			t.Error(err)
		}
	}()
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeInUse)
}

func TestComputePurgeResumesAnInterruptedDelete(t *testing.T) {
	f := keptVM(t)
	store := newKeepStore(f.a.cfg.DataDir)
	rec, _, err := store.load(f.old)
	if err != nil {
		t.Fatal(err)
	}
	// A kill after the gates passed and part of g1 was unlinked: the re-hash would now fail,
	// and the journal says the delete had already been decided.
	rec.Phase = keepPhasePurging
	if err := store.save(rec); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.old, "g1", "disk-0.raw")); err != nil {
		t.Fatal(err)
	}
	out, err := f.purge(t, f.old, false)
	if err != nil || !out.Completed {
		t.Fatalf("resume: %+v %v", out, err)
	}
	if _, err := os.Lstat(filepath.Join(f.old, "g1")); !os.IsNotExist(err) {
		t.Fatalf("resume left g1: %v", err)
	}
}

func TestComputePurgeVolumeFile(t *testing.T) {
	requireRoot(t)
	f := newKeepFixture(t)
	from := filepath.Join(f.base, "pool-a", "g1-0.qcow2")
	sibling := filepath.Join(f.base, "pool-a", "g2-0.qcow2")
	f.write(t, from, "v1", 0o600)
	f.write(t, sibling, "v2", 0o600)
	to := filepath.Join(f.base, "pool-b", "g1-0.qcow2")
	if _, err := f.migrate(t, ComputeMigrate{Volumes: []ComputeMove{{Kind: "disk", From: from, To: to}}, KeepSource: true}); err != nil {
		t.Fatal(err)
	}
	out, err := f.purge(t, from, false)
	if err != nil || !out.Completed {
		t.Fatalf("volume purge: %+v %v", out, err)
	}
	if _, err := os.Lstat(from); !os.IsNotExist(err) {
		t.Fatalf("volume survived: %v", err)
	}
	if readFile(t, sibling) != "v2" || readFile(t, to) != "v1" {
		t.Fatal("the volume purge touched another file")
	}
}

func TestComputePurgeRejectsABadPath(t *testing.T) {
	f := newKeepFixture(t)
	for _, p := range []string{"", "relative/dir", "/etc", "/tmp/../etc/x", "/"} {
		out, err := f.purge(t, p, false)
		if err == nil || out == nil || out.Refusal != dataRootCodeInvalidPath {
			t.Fatalf("%q: %+v %v", p, out, err)
		}
	}
}
