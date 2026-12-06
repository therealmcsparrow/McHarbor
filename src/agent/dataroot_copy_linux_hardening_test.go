// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// bindOrSkip bind-mounts src at dst for the test; the mount tests need a privileged container.
func bindOrSkip(t *testing.T, src, dst string) {
	t.Helper()
	if err := unix.Mount(src, dst, "", unix.MS_BIND, ""); err != nil {
		t.Skipf("bind mount needs CAP_SYS_ADMIN (run with --privileged): %v", err)
	}
	t.Cleanup(func() {
		if err := unix.Unmount(dst, unix.MNT_DETACH); err != nil {
			t.Errorf("unmount %s: %v", dst, err)
		}
	})
}

// victim is a folder beside both roots that a bind mount inside the item aliases.
func victim(t *testing.T, f *moveFixture) string {
	t.Helper()
	v := filepath.Join(f.base, "victim")
	if err := os.MkdirAll(v, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v, "secret.txt"), []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	return v
}

// assertMountRefused runs copy, verify's walk and removeItem over an item with a mount inside it:
// each refuses with in_use, nothing of the victim reaches the new root, and nothing is deleted.
func assertMountRefused(t *testing.T, f *moveFixture, victimFile string) {
	t.Helper()
	ctx := context.Background()
	if _, err := f.m.copyItem(ctx, f.from, f.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeInUse {
		t.Errorf("copy over a mount = %v, want %s", err, dataRootCodeInUse)
	}
	for _, p := range []string{f.dst("alias/secret.txt"), f.dst("one")} {
		if pathExists(p) {
			t.Errorf("copy pulled %s through the mount", p)
		}
	}
	var walkErr error
	for _, err := range f.m.walk(ctx, f.from, "app") {
		if err != nil {
			walkErr = err
			break
		}
	}
	if dataRootCodeOf(walkErr) != dataRootCodeInUse {
		t.Errorf("verify walk over a mount = %v, want %s", walkErr, dataRootCodeInUse)
	}
	if _, err := f.m.removeItem(ctx, f.from, "app", []string{f.to}, nil); dataRootCodeOf(err) != dataRootCodeInUse {
		t.Errorf("removeItem over a mount = %v, want %s", err, dataRootCodeInUse)
	}
	if b, err := os.ReadFile(victimFile); err != nil || string(b) != "precious" {
		t.Fatalf("the victim outside the item is gone or changed: %q %v", b, err)
	}
	if !pathExists(f.src("plain")) {
		t.Fatal("a refused removal deleted part of the item")
	}
}

// TestCopyRefusesASameDeviceBindMountInsideTheItem ports the security review's proof: a bind of a
// folder on the same filesystem has the same st_dev, so only the mount ID shows it.
// Needs --privileged.
func TestCopyRefusesASameDeviceBindMountInsideTheItem(t *testing.T) {
	f := newMoveFixture(t)
	f.write(t, "plain", "p", 0o644)
	v := victim(t, f)
	if err := os.MkdirAll(f.src("alias"), 0o755); err != nil {
		t.Fatal(err)
	}
	bindOrSkip(t, v, f.src("alias"))
	assertMountRefused(t, f, filepath.Join(v, "secret.txt"))
}

// TestCopyRefusesASingleFileBindMountInsideTheItem covers a mount on a regular file, which no
// directory-only st_dev test ever looks at. Needs --privileged.
func TestCopyRefusesASingleFileBindMountInsideTheItem(t *testing.T) {
	f := newMoveFixture(t)
	f.write(t, "plain", "p", 0o644)
	f.write(t, "one", "placeholder", 0o644)
	v := victim(t, f)
	bindOrSkip(t, filepath.Join(v, "secret.txt"), f.src("one"))
	assertMountRefused(t, f, filepath.Join(v, "secret.txt"))
}

// hugeSparse creates a file of the largest logical size the filesystem takes (8 EiB on tmpfs,
// XFS and btrfs, 16 TiB on ext4) with a few bytes of data near its start and its end.
func hugeSparse(t *testing.T, p string) int64 {
	t.Helper()
	fh, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := fh.Close(); err != nil {
			t.Error(err)
		}
	}()
	var size int64
	for _, s := range []int64{1<<63 - 1<<20, 1 << 50, 16<<40 - 1<<20, 1 << 40} {
		if fh.Truncate(s) == nil {
			size = s
			break
		}
	}
	if size == 0 {
		t.Skip("the filesystem takes no large sparse file")
	}
	for _, off := range []int64{4096, size - 4096} {
		if _, err := fh.WriteAt([]byte("data"), off); err != nil {
			t.Fatal(err)
		}
	}
	return size
}

// TestVerifyHashesDataExtentsNotTheLogicalSize ports the review's sparse proof: an 8 EiB file with
// a few bytes of data is hashed by its extents and the hole layout, so verify ends in seconds.
func TestVerifyHashesDataExtentsNotTheLogicalSize(t *testing.T) {
	f := newMoveFixture(t)
	size := hugeSparse(t, f.src("bomb"))
	start := time.Now()
	var read int64
	for _, err := range f.m.(*linuxMover).walkWith(context.Background(), f.from, "app", walkOpts{bytes: func(n int64) { read += n }}) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if read > 64<<20 {
		t.Fatalf("hashed %d bytes of a %d-byte file with two small extents", read, size)
	}
	f.copy(t)
	if mism := f.verify(t); len(mism) != 0 {
		t.Fatalf("verify of the sparse copy: %v", mism)
	}
	if time.Since(start) > 30*time.Second {
		t.Fatalf("walk, copy and verify of a sparse file took %s", time.Since(start))
	}
	// Data where the source has a hole is a content difference, not a layout detail.
	fh, err := os.OpenFile(f.dst("bomb"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fh.WriteAt([]byte{1}, size/2); err != nil {
		t.Fatal(err)
	}
	if err := fh.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(f.dst("bomb"), statTime(t, f.src("bomb")), statTime(t, f.src("bomb"))); err != nil {
		t.Fatal(err)
	}
	if mism := f.verify(t); len(mism) == 0 {
		t.Fatal("verify missed a byte written into a hole of the copy")
	}
}

func statTime(t *testing.T, p string) time.Time {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime()
}

// TestContentHashIgnoresHowZerosAreStored pins the canonical form: a written block of zeros and a
// hole hash the same, so a target filesystem with another allocation granularity still verifies.
func TestContentHashIgnoresHowZerosAreStored(t *testing.T) {
	f := newMoveFixture(t)
	dense := make([]byte, 3*4096+100)
	copy(dense[4096:], "middle")
	dense[len(dense)-1] = 'z'
	f.write(t, "dense", string(dense), 0o644)
	fh, err := os.Create(f.src("sparse"))
	if err != nil {
		t.Fatal(err)
	}
	if err := fh.Truncate(int64(len(dense))); err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		off int64
		b   []byte
	}{{4096, []byte("middle")}, {int64(len(dense) - 1), []byte("z")}} {
		if _, err := fh.WriteAt(w.b, w.off); err != nil {
			t.Fatal(err)
		}
	}
	if err := fh.Close(); err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	for e, err := range f.m.walk(context.Background(), f.from, "app") {
		if err != nil {
			t.Fatal(err)
		}
		sums[e.Path] = e.Sha256
	}
	if sums["dense"] == "" || sums["dense"] != sums["sparse"] {
		t.Fatalf("same content, different hash: %v", sums)
	}
	f.write(t, "other", string(append(bytes.Clone(dense[:len(dense)-1]), 'y')), 0o644)
	for e, err := range f.m.walk(context.Background(), f.from, "app") {
		if err != nil {
			t.Fatal(err)
		}
		if e.Path == "other" && e.Sha256 == sums["dense"] {
			t.Fatal("different content, same hash")
		}
	}
}

// fileCapV2 is a VFS_CAP_REVISION_2 security.capability value granting cap_net_raw.
var fileCapV2 = []byte{1, 0, 0, 2, 0, 0x20, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

// TestCopyStripsCapabilitiesAndSetIDBits ports the review's capability proof: the new copy keeps
// neither a file capability nor a setuid/setgid bit, the result names each stripped path, and
// verify, seal and the old-copy re-hash all accept the strip.
func TestCopyStripsCapabilitiesAndSetIDBits(t *testing.T) {
	f := newMoveFixture(t)
	f.write(t, "tool", "#!/bin/sh\n", 0o755)
	f.write(t, "suid", "x", 0o755)
	f.write(t, "sgid", "x", 0o711)
	f.write(t, "plain", "x", 0o755)
	// os.Chmod takes os.ModeSetuid, not the raw bits, so the raw call sets them.
	for rel, mode := range map[string]uint32{"suid": 0o4755, "sgid": 0o2711, "": 0o2775} {
		if err := unix.Chmod(f.src(rel), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Setxattr(f.src("tool"), "security.capability", fileCapV2, 0); err != nil {
		t.Skipf("setting a file capability needs CAP_SETFCAP: %v", err)
	}
	if err := unix.Setxattr(f.src("tool"), "user.keep", []byte("v"), 0); err != nil {
		t.Skipf("user xattrs unsupported: %v", err)
	}
	if err := os.Link(f.src("suid"), f.src("suid-again")); err != nil {
		t.Fatal(err)
	}
	s := moveState(t, f)
	var cr CopyResult
	if err := json.Unmarshal(mustOp(t, s, OpCopy, copyBody(f)), &cr); err != nil {
		t.Fatal(err)
	}
	slices.Sort(cr.Stripped)
	if want := []string{"sgid", "suid", "tool"}; !slices.Equal(cr.Stripped, want) {
		t.Fatalf("stripped %v, want %v", cr.Stripped, want)
	}
	if _, err := unix.Getxattr(f.dst("tool"), "security.capability", make([]byte, 64)); err == nil {
		t.Fatal("the new copy keeps security.capability")
	}
	if _, err := unix.Getxattr(f.dst("tool"), "user.keep", make([]byte, 8)); err != nil {
		t.Fatalf("an ordinary xattr was dropped too: %v", err)
	}
	for rel, want := range map[string]uint32{"suid": 0o755, "suid-again": 0o755, "sgid": 0o711, "plain": 0o755, "": 0o2775} {
		if st := statT(t, f.dst(rel)); st.Mode&0o7777 != want {
			t.Errorf("%q mode %o, want %o", rel, st.Mode&0o7777, want)
		}
	}
	var vr VerifyResult
	if err := json.Unmarshal(mustOp(t, s, OpVerify, testRef), &vr); err != nil || len(vr.Mismatches) != 0 {
		t.Fatalf("verify after the strip: %+v %v", vr, err)
	}
	for _, op := range []string{OpSeal, OpSwitched} {
		mustOp(t, s, op, testRef)
	}
	if st := statT(t, f.src("suid")); st.Mode&0o7777 != 0o4555 {
		t.Fatalf("the sealed old copy lost its setuid bit: %o", st.Mode&0o7777)
	}
	mustOp(t, s, OpDelete, deleteBody(f))
}

// TestCopyWarnsWhenTrustedXattrsCannotBeSeen covers the helper container: without CAP_SYS_ADMIN
// the kernel hides trusted.* names, so neither copy nor verify can see them and the result says so.
func TestCopyWarnsWhenTrustedXattrsCannotBeSeen(t *testing.T) {
	for _, canSee := range []bool{false, true} {
		f := newMoveFixture(t)
		f.write(t, "a", "a", 0o644)
		old := dataRootSeesTrustedXattrs
		dataRootSeesTrustedXattrs = func() bool { return canSee }
		res, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, nil)
		dataRootSeesTrustedXattrs = old
		if err != nil {
			t.Fatal(err)
		}
		warned := slices.ContainsFunc(res.Warnings, func(c Check) bool { return c.Code == dataRootWarnTrustedXattrsUnseen })
		if warned == canSee {
			t.Errorf("canSee=%v: warnings %+v", canSee, res.Warnings)
		}
	}
}
