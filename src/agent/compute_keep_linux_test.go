// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/compute/lxc"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// keepFixture is an old and a new compute root side by side, an agent data dir and a runtime
// whose sent frames are captured.
type keepFixture struct {
	base, old, new string
	a              *Agent
	rt             *computeRuntime
	mu             sync.Mutex
	sent           []WSMessage
}

func newKeepFixture(t *testing.T) *keepFixture {
	t.Helper()
	base := t.TempDir()
	f := &keepFixture{base: base, old: filepath.Join(base, "old", "vm"), new: filepath.Join(base, "new", "compute", "vm")}
	if err := os.MkdirAll(f.old, 0o755); err != nil {
		t.Fatal(err)
	}
	f.a = &Agent{cfg: Config{DataDir: filepath.Join(base, "data")}, logger: slog.New(slog.DiscardHandler)}
	f.rt = &computeRuntime{logger: slog.New(slog.DiscardHandler), send: func(m WSMessage) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.sent = append(f.sent, m)
		return nil
	}}
	vmRoot, ctRoot := vm.RuntimeRoot(), lxc.RuntimeRoot()
	t.Cleanup(func() {
		vm.SetRuntimeRoot(vmRoot)
		lxc.SetRuntimeRoot(ctRoot)
	})
	vm.SetRuntimeRoot(filepath.Join(base, "current", "vm"))
	lxc.SetRuntimeRoot(filepath.Join(base, "current", "ct"))
	return f
}

func (f *keepFixture) write(t *testing.T, p, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func (f *keepFixture) migrate(t *testing.T, req ComputeMigrate) (*ComputeMigrate, error) {
	t.Helper()
	return f.rt.migrate(context.Background(), f.a, WSMessage{Type: MsgComputeMigrateRequest, ID: "m1",
		Compute: &ComputePayload{EnvID: "env-1", Migrate: &req}})
}

func (f *keepFixture) keepVM(t *testing.T) *ComputeMigrate {
	t.Helper()
	out, err := f.migrate(t, ComputeMigrate{Roots: &ComputeRoots{VMRoot: f.new}, VMFrom: f.old, KeepSource: true})
	if err != nil {
		t.Fatalf("keep-source migrate: %v", err)
	}
	if len(out.Failures) > 0 {
		t.Fatalf("keep-source migrate failures: %+v", out.Failures)
	}
	return out
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestComputeMigratePlanEchoesKeepSource(t *testing.T) {
	f := newKeepFixture(t)
	f.write(t, filepath.Join(f.old, "g1", "args.json"), "{}", 0o600)
	for _, keep := range []bool{true, false} {
		out, err := f.migrate(t, ComputeMigrate{Plan: true, Roots: &ComputeRoots{VMRoot: f.new}, VMFrom: f.old, KeepSource: keep})
		if err != nil {
			t.Fatalf("plan keep=%v: %v", keep, err)
		}
		if out.KeepSource != keep {
			t.Fatalf("plan keep=%v echoed keepSource=%v", keep, out.KeepSource)
		}
		if out.Entries != 1 {
			t.Fatalf("plan keep=%v counted %d entries, want 1", keep, out.Entries)
		}
	}
	if _, err := os.Stat(f.new); !os.IsNotExist(err) {
		t.Fatalf("a plan created the destination: %v", err)
	}
}

func TestComputeMigrateKeepSourceCopiesAndKeepsTheSource(t *testing.T) {
	requireRoot(t)
	f := newKeepFixture(t)
	disk := filepath.Join(f.old, "g1", "disk-0.raw")
	f.write(t, filepath.Join(f.old, "g1", "args.json"), `{"name":"g1"}`, 0o600)
	f.write(t, filepath.Join(f.old, "loose.iso"), "iso-bytes", 0o644)
	f.write(t, filepath.Join(f.old, "g1", "helper"), "#!/bin/sh\n", 0o4755)
	// A sparse disk: 64 MiB logical, one written block.
	if err := os.WriteFile(disk, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fh, err := os.OpenFile(disk, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fh.WriteAt([]byte("boot"), 32<<20); err != nil {
		t.Fatal(err)
	}
	if err := fh.Truncate(64 << 20); err != nil {
		t.Fatal(err)
	}
	if err := fh.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("disk-0.raw", filepath.Join(f.old, "g1", "current")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(disk, "user.mcharbor", []byte("x"), 0); err != nil {
		t.Logf("user xattrs unsupported here: %v", err)
	}

	out := f.keepVM(t)
	if !out.KeepSource || !out.Completed {
		t.Fatalf("reply keepSource=%v completed=%v", out.KeepSource, out.Completed)
	}

	// The source is untouched.
	if got := readFile(t, filepath.Join(f.old, "g1", "args.json")); got != `{"name":"g1"}` {
		t.Fatalf("source args.json = %q", got)
	}
	if got := readFile(t, filepath.Join(f.old, "loose.iso")); got != "iso-bytes" {
		t.Fatalf("source loose.iso = %q", got)
	}
	if st, err := os.Stat(disk); err != nil || st.Size() != 64<<20 {
		t.Fatalf("source disk after keep: %v %v", st, err)
	}

	// The copy is complete, sparse, without setuid, and keeps the link as a link.
	if got := readFile(t, filepath.Join(f.new, "loose.iso")); got != "iso-bytes" {
		t.Fatalf("copied loose.iso = %q", got)
	}
	newDisk := filepath.Join(f.new, "g1", "disk-0.raw")
	var st unix.Stat_t
	if err := unix.Stat(newDisk, &st); err != nil {
		t.Fatal(err)
	}
	if st.Size != 64<<20 || st.Blocks*512 > 4<<20 {
		t.Fatalf("copied disk size %d allocated %d: not sparse", st.Size, st.Blocks*512)
	}
	if info, err := os.Stat(filepath.Join(f.new, "g1", "helper")); err != nil || info.Mode()&os.ModeSetuid != 0 {
		t.Fatalf("copied helper kept setuid: %v %v", info, err)
	}
	if target, err := os.Readlink(filepath.Join(f.new, "g1", "current")); err != nil || target != "disk-0.raw" {
		t.Fatalf("copied symlink: %q %v", target, err)
	}

	// Both items are reported moved and recorded for a later purge.
	var froms []string
	for _, m := range out.Moved {
		if m.Kind == "vm" {
			froms = append(froms, m.From)
		}
	}
	slices.Sort(froms)
	if !slices.Equal(froms, []string{filepath.Join(f.old, "g1"), filepath.Join(f.old, "loose.iso")}) {
		t.Fatalf("moved = %v", froms)
	}
	rec, ok, err := newKeepStore(f.a.cfg.DataDir).load(f.old)
	if err != nil || !ok {
		t.Fatalf("keep record for %s: ok=%v err=%v", f.old, ok, err)
	}
	if rec.Phase != keepPhaseKept || rec.To != f.new || len(rec.Items) != 2 {
		t.Fatalf("keep record = %+v", rec)
	}
	if vm.RuntimeRoot() != f.new {
		t.Fatalf("runtime VM root = %s, want the copy", vm.RuntimeRoot())
	}
}

func TestComputeMigrateKeepSourceNeverOverwritesATarget(t *testing.T) {
	requireRoot(t)
	f := newKeepFixture(t)
	f.write(t, filepath.Join(f.old, "g1", "args.json"), "old", 0o600)
	f.write(t, filepath.Join(f.new, "g1", "args.json"), "already there", 0o600)

	out, err := f.migrate(t, ComputeMigrate{Roots: &ComputeRoots{VMRoot: f.new}, VMFrom: f.old, KeepSource: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Failures) != 1 || out.Failures[0].Path != filepath.Join(f.old, "g1") {
		t.Fatalf("failures = %+v, want g1", out.Failures)
	}
	if got := readFile(t, filepath.Join(f.new, "g1", "args.json")); got != "already there" {
		t.Fatalf("target overwritten: %q", got)
	}
	if got := readFile(t, filepath.Join(f.old, "g1", "args.json")); got != "old" {
		t.Fatalf("source changed: %q", got)
	}
	if rec, ok, err := newKeepStore(f.a.cfg.DataDir).load(f.old); ok || err != nil {
		t.Fatalf("a failed item was recorded as kept: %+v %v", rec, err)
	}
}

func TestComputeMigrateKeepSourceVolumeFile(t *testing.T) {
	requireRoot(t)
	f := newKeepFixture(t)
	from := filepath.Join(f.base, "pool-a", "g1-0.qcow2")
	to := filepath.Join(f.base, "pool-b", "g1-0-moved.qcow2")
	f.write(t, from, "volume-bytes", 0o600)

	out, err := f.migrate(t, ComputeMigrate{Volumes: []ComputeMove{{Kind: "disk", From: from, To: to, GuestID: "g1"}}, KeepSource: true})
	if err != nil || len(out.Failures) > 0 {
		t.Fatalf("volume keep: %v %+v", err, out)
	}
	if readFile(t, from) != "volume-bytes" || readFile(t, to) != "volume-bytes" {
		t.Fatal("volume not copied with its source kept")
	}
	rec, ok, err := newKeepStore(f.a.cfg.DataDir).load(from)
	if err != nil || !ok || len(rec.Items) != 1 || rec.Items[0].Name != "g1-0.qcow2" {
		t.Fatalf("volume keep record = %+v ok=%v err=%v", rec, ok, err)
	}
}

func TestComputeMigrateWithoutKeepSourceStillMoves(t *testing.T) {
	f := newKeepFixture(t)
	f.write(t, filepath.Join(f.old, "g1", "args.json"), "{}", 0o600)
	out, err := f.migrate(t, ComputeMigrate{Roots: &ComputeRoots{VMRoot: f.new}, VMFrom: f.old})
	if err != nil || len(out.Failures) > 0 || out.KeepSource {
		t.Fatalf("move: %v %+v", err, out)
	}
	if _, err := os.Stat(filepath.Join(f.old, "g1")); !os.IsNotExist(err) {
		t.Fatalf("a plain move left its source: %v", err)
	}
	if !bytes.Equal([]byte(readFile(t, filepath.Join(f.new, "g1", "args.json"))), []byte("{}")) {
		t.Fatal("plain move lost the file")
	}
}

func TestKeptCounterpart(t *testing.T) {
	dir := t.TempDir()
	newDisk := filepath.Join(dir, "new", "g1", "base.qcow2")
	if err := os.MkdirAll(filepath.Dir(newDisk), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newDisk, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	relocs := []keptReloc{{from: filepath.Join(dir, "old"), to: filepath.Join(dir, "new")}}
	if got, ok := keptCounterpart(filepath.Join(dir, "old", "g1", "base.qcow2"), relocs); !ok || got != newDisk {
		t.Fatalf("counterpart = %q %v", got, ok)
	}
	for _, p := range []string{filepath.Join(dir, "older", "g1", "base.qcow2"), filepath.Join(dir, "old", "g1", "missing.qcow2"), ""} {
		if got, ok := keptCounterpart(p, relocs); ok {
			t.Fatalf("%q mapped to %q", p, got)
		}
	}
}

func TestComputeMigrateKeepSourceRebasesCopiesOffTheSource(t *testing.T) {
	requireRoot(t)
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("needs qemu-img")
	}
	f := newKeepFixture(t)
	oldDisks, newDisks := filepath.Join(f.base, "old-disks"), filepath.Join(f.base, "new-disks")
	if err := os.MkdirAll(oldDisks, 0o755); err != nil {
		t.Fatal(err)
	}
	base, overlay := filepath.Join(oldDisks, "base.qcow2"), filepath.Join(oldDisks, "g1-0.qcow2")
	for _, args := range [][]string{
		{"create", "-f", "qcow2", base, "16M"},
		{"create", "-f", "qcow2", "-b", base, "-F", "qcow2", overlay},
	} {
		if out, err := exec.Command("qemu-img", args...).CombinedOutput(); err != nil {
			t.Fatalf("qemu-img %v: %v %s", args, err, out)
		}
	}
	out, err := f.migrate(t, ComputeMigrate{DiskFrom: oldDisks, DiskTo: newDisks, KeepSource: true})
	if err != nil || len(out.Failures) > 0 {
		t.Fatalf("keep disk move: %v %+v", err, out)
	}
	if got, _ := imageBacking(context.Background(), filepath.Join(newDisks, "g1-0.qcow2")); got != "base.qcow2" {
		t.Fatalf("the copy still names %q", got)
	}
	if got, _ := imageBacking(context.Background(), overlay); got != base {
		t.Fatalf("the kept source was edited: backing %q", got)
	}
}
