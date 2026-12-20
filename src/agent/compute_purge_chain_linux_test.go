// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeQcow2 writes a minimal qcow2 v3 header naming backing (absolute or relative), the
// way qemu-img lays it out: the name sits after the header at backing_file_offset.
func writeQcow2(t *testing.T, p, backing string) {
	t.Helper()
	hdr := make([]byte, 512)
	be := binary.BigEndian
	be.PutUint32(hdr[0:], 0x514649fb)
	be.PutUint32(hdr[4:], 3)
	if backing != "" {
		be.PutUint64(hdr[8:], 256)
		be.PutUint32(hdr[16:], uint32(len(backing)))
		copy(hdr[256:], backing)
	}
	be.PutUint32(hdr[20:], 16)
	be.PutUint64(hdr[24:], 16<<20)
	be.PutUint32(hdr[96:], 4)
	be.PutUint32(hdr[100:], 104)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, hdr, 0o600); err != nil {
		t.Fatal(err)
	}
}

// keptBase is keptVM with a base image in the old location, and its copy in the new one.
func keptBase(t *testing.T, before func(f *keepFixture)) (*keepFixture, string) {
	t.Helper()
	requireRoot(t)
	f := newKeepFixture(t)
	f.write(t, filepath.Join(f.old, "g1", "args.json"), `{"disk":"x"}`, 0o600)
	base := filepath.Join(f.old, "base.qcow2")
	writeQcow2(t, base, "")
	if before != nil {
		before(f)
	}
	f.keepVM(t)
	return f, base
}

// wantReferencedBy purges f.old after removing the base's copy, so the referencing image has
// nothing to be repointed at and the purge must refuse.
func wantReferencedBy(t *testing.T, f *keepFixture, base, who string) {
	t.Helper()
	if err := os.Remove(filepath.Join(f.new, filepath.Base(base))); err != nil {
		t.Fatal(err)
	}
	out, err := f.purge(t, f.old, false)
	wantRefusal(t, out, err, purgeCodeReferenced)
	if !strings.Contains(strings.Join(out.Detail, " "), who) {
		t.Fatalf("detail does not name %s: %v", who, out.Detail)
	}
	if _, err := os.Stat(base); err != nil {
		t.Fatalf("a base image still backing a disk was removed: %v", err)
	}
}

func TestComputePurgeRefusesWhileAPoolOverlayBacksOntoIt(t *testing.T) {
	f, base := keptBase(t, nil)
	reg, err := newPoolRegistry(filepath.Join(f.base, "reg"))
	if err != nil {
		t.Fatal(err)
	}
	reg.validate = func(string, string) error { return nil }
	pool := filepath.Join(f.base, "pool")
	reg.state.Pools["p1"] = poolRegistryEntry{Backend: "dir", Target: pool}
	f.rt.poolRegistry = reg
	// A stopped linked clone: nothing has it open and no guest JSON names the base.
	writeQcow2(t, filepath.Join(pool, "g9-0.qcow2"), base)
	wantReferencedBy(t, f, base, "g9-0.qcow2")
}

func TestComputePurgeRefusesWhenTheChainReachesItThroughAnotherImage(t *testing.T) {
	f, base := keptBase(t, nil)
	mid := filepath.Join(f.base, "elsewhere", "mid.qcow2")
	// Relative, as qemu resolves it: against the directory of the image naming it.
	rel, err := filepath.Rel(filepath.Dir(mid), base)
	if err != nil {
		t.Fatal(err)
	}
	writeQcow2(t, mid, rel)
	writeQcow2(t, filepath.Join(f.new, "g2", "disk-0.qcow2"), mid)
	wantReferencedBy(t, f, base, "disk-0.qcow2")
}

func TestComputePurgeRefusesWhileARunningGuestsDiskBacksOntoIt(t *testing.T) {
	f, base := keptBase(t, nil)
	top := filepath.Join(f.base, "run", "top.qcow2")
	writeQcow2(t, top, base)
	argv, err := json.Marshal(map[string][]string{"argv": {"qemu-system-x86_64", "-blockdev", "driver=file,node-name=f0,filename=" + top}})
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, filepath.Join(f.new, "g3", "args.json"), string(argv), 0o600)
	wantReferencedBy(t, f, base, "top.qcow2")
}

func TestComputePurgeRefusesWhileALedgeredVolumeBacksOntoIt(t *testing.T) {
	f, base := keptBase(t, nil)
	f.rt.backedVolumes = &backedVolumeLedger{path: filepath.Join(f.base, "ledger.json")}
	vol := filepath.Join(f.base, "led", "v.qcow2")
	writeQcow2(t, vol, base)
	if err := f.rt.backedVolumes.record(vol); err != nil {
		t.Fatal(err)
	}
	wantReferencedBy(t, f, base, "v.qcow2")
}

func TestComputePurgeIgnoresChainsThatStayOutsideIt(t *testing.T) {
	var clone string
	f, base := keptBase(t, func(f *keepFixture) {
		// A clone inside the old location backs onto the old base by a relative name, so its copy
		// backs onto the copy; the ledger still names the old clone, which goes with the base.
		clone = filepath.Join(f.old, "g1", "clone.qcow2")
		writeQcow2(t, clone, "../base.qcow2")
	})
	f.rt.backedVolumes = &backedVolumeLedger{path: filepath.Join(f.base, "ledger.json")}
	if err := f.rt.backedVolumes.record(clone); err != nil {
		t.Fatal(err)
	}
	// The copy's own chain points at the copy.
	writeQcow2(t, filepath.Join(f.new, "g2", "disk-0.qcow2"), filepath.Join(f.new, "base.qcow2"))
	out, err := f.purge(t, f.old, false)
	if err != nil || !out.Completed {
		t.Fatalf("purge refused a location no outside chain reaches: %+v %v", out, err)
	}
	if _, err := os.Lstat(base); !os.IsNotExist(err) {
		t.Fatalf("the old base survived: %v", err)
	}
}

func TestQcow2BackingReadsWhatQemuImgWrote(t *testing.T) {
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("needs qemu-img")
	}
	dir := t.TempDir()
	base, overlay := filepath.Join(dir, "base.qcow2"), filepath.Join(dir, "overlay.qcow2")
	for _, args := range [][]string{
		{"create", "-f", "qcow2", base, "16M"},
		{"create", "-f", "qcow2", "-b", base, "-F", "qcow2", overlay},
	} {
		if out, err := exec.Command("qemu-img", args...).CombinedOutput(); err != nil {
			t.Fatalf("qemu-img %v: %v %s", args, err, out)
		}
	}
	if got, ok := qcow2Backing(overlay); !ok || got != base {
		t.Fatalf("overlay backing = %q %v", got, ok)
	}
	if got, ok := qcow2Backing(base); !ok || got != "" {
		t.Fatalf("base backing = %q %v", got, ok)
	}
	if got, _ := imageBacking(context.Background(), overlay); got != base {
		t.Fatalf("qemu-img disagrees: %q", got)
	}
}

func TestQcow2BackingRefusesWhatIsNotQcow2(t *testing.T) {
	dir := t.TempDir()
	raw := filepath.Join(dir, "disk.raw")
	if err := os.WriteFile(raw, []byte("QFI not really"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := qcow2Backing(raw); ok || got != "" {
		t.Fatalf("raw file read as qcow2: %q %v", got, ok)
	}
	hand := filepath.Join(dir, "hand.qcow2")
	writeQcow2(t, hand, "../base.qcow2")
	if got, ok := qcow2Backing(hand); !ok || got != "../base.qcow2" {
		t.Fatalf("hand-written header backing = %q %v", got, ok)
	}
}

// qemuImg runs qemu-img or skips the test on a host without it.
func qemuImg(t *testing.T, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("needs qemu-img")
	}
	if out, err := exec.Command("qemu-img", args...).CombinedOutput(); err != nil {
		t.Fatalf("qemu-img %v: %v %s", args, err, out)
	}
}

// keptRealBase is keptVM with a real qcow2 base image in the old location, copied with it.
func keptRealBase(t *testing.T) (*keepFixture, string) {
	t.Helper()
	requireRoot(t)
	f := newKeepFixture(t)
	f.write(t, filepath.Join(f.old, "g1", "args.json"), `{"disk":"x"}`, 0o600)
	base := filepath.Join(f.old, "base.qcow2")
	qemuImg(t, "create", "-f", "qcow2", base, "16M")
	f.keepVM(t)
	return f, base
}

func TestComputePurgeRebasesALinkedCloneOntoTheCopyBeforeDeletingTheBase(t *testing.T) {
	f, base := keptRealBase(t)
	reg, err := newPoolRegistry(filepath.Join(f.base, "reg"))
	if err != nil {
		t.Fatal(err)
	}
	reg.validate = func(string, string) error { return nil }
	pool := filepath.Join(f.base, "pool")
	reg.state.Pools["p1"] = poolRegistryEntry{Backend: "dir", Target: pool}
	f.rt.poolRegistry = reg
	clone := filepath.Join(pool, "g9-0.qcow2")
	if err := os.MkdirAll(pool, 0o755); err != nil {
		t.Fatal(err)
	}
	qemuImg(t, "create", "-f", "qcow2", "-b", base, "-F", "qcow2", clone)

	// The plan passes, because the clone can be repointed, and changes nothing.
	if out, err := f.purge(t, f.old, true); err != nil {
		t.Fatalf("plan refused a clone it can rebase: %+v %v", out, err)
	}
	if got, _ := imageBacking(context.Background(), clone); got != base {
		t.Fatalf("a plan rewrote the clone: backing %q", got)
	}

	out, err := f.purge(t, f.old, false)
	if err != nil || !out.Completed {
		t.Fatalf("purge refused a rebasable clone: %+v %v", out, err)
	}
	copyOfBase := filepath.Join(f.new, "base.qcow2")
	if got, _ := imageBacking(context.Background(), clone); got != copyOfBase {
		t.Fatalf("clone backs onto %q, want the copy %q", got, copyOfBase)
	}
	if _, err := os.Lstat(base); !os.IsNotExist(err) {
		t.Fatalf("the old base survived: %v", err)
	}
	if out, err := exec.Command("qemu-img", "check", clone).CombinedOutput(); err != nil {
		t.Fatalf("the rebased clone no longer opens: %v %s", err, out)
	}
}

func TestComputePurgeRefusesACloneWhoseBaseHasNoCopy(t *testing.T) {
	f, base := keptRealBase(t)
	clone := filepath.Join(f.base, "elsewhere", "clone.qcow2")
	if err := os.MkdirAll(filepath.Dir(clone), 0o755); err != nil {
		t.Fatal(err)
	}
	qemuImg(t, "create", "-f", "qcow2", "-b", base, "-F", "qcow2", clone)
	f.rt.backedVolumes = &backedVolumeLedger{path: filepath.Join(f.base, "ledger.json")}
	if err := f.rt.backedVolumes.record(clone); err != nil {
		t.Fatal(err)
	}
	wantReferencedBy(t, f, base, "clone.qcow2")
	if got, _ := imageBacking(context.Background(), clone); got != base {
		t.Fatalf("a refused purge still rewrote the clone: backing %q", got)
	}
}
