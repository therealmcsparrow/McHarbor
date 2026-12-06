// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// moveFixture is an old root and a new root side by side, with the item folder "app" in the old one.
type moveFixture struct {
	base, from, to string
	m              dataRootMover
}

func newMoveFixture(t *testing.T) *moveFixture {
	t.Helper()
	requireRoot(t)
	base := t.TempDir()
	f := &moveFixture{base: base, from: filepath.Join(base, "old"), to: filepath.Join(base, "new")}
	for _, d := range []string{f.from, f.to, filepath.Join(f.from, "app")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m, err := newDataRootMover("/")
	if err != nil {
		t.Fatal(err)
	}
	f.m = m
	return f
}

func (f *moveFixture) src(rel string) string { return filepath.Join(f.from, "app", rel) }
func (f *moveFixture) dst(rel string) string { return filepath.Join(f.to, "app", rel) }

func (f *moveFixture) write(t *testing.T, rel, content string, mode os.FileMode) {
	t.Helper()
	p := f.src(rel)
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

func (f *moveFixture) copy(t *testing.T) CopyResult {
	t.Helper()
	res, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, nil)
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	return res
}

func (f *moveFixture) verify(t *testing.T) []string {
	t.Helper()
	var buf bytes.Buffer
	_, mism, err := f.m.verifyItem(context.Background(), f.from, f.to, "app", newManifestWriter(&buf), nil)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	return mism
}

func setTimes(t *testing.T, p string, sec int64) {
	t.Helper()
	ts := []unix.Timespec{{Sec: sec, Nsec: 123456789}, {Sec: sec, Nsec: 987654321}}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, p, ts, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		t.Fatal(err)
	}
}

// posixACL builds a system.posix_acl_access value: user::rw-, user:1234:r--, group::r--, mask::r--, other::---.
func posixACL() []byte {
	var b bytes.Buffer
	put := func(v any) { errlog.Log(binary.Write(&b, binary.LittleEndian, v)) }
	put(uint32(2))
	for _, e := range []struct {
		tag, perm uint16
		id        uint32
	}{{1, 6, 0xffffffff}, {2, 4, 1234}, {4, 4, 0xffffffff}, {0x10, 4, 0xffffffff}, {0x20, 0, 0xffffffff}} {
		put(e.tag)
		put(e.perm)
		put(e.id)
	}
	return b.Bytes()
}

func setXattrOrSkip(t *testing.T, p, name string, val []byte) {
	t.Helper()
	if err := unix.Lsetxattr(p, name, val, 0); err != nil {
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
			t.Skipf("filesystem under %s has no %s support", p, name)
		}
		t.Fatalf("setxattr %s on %s: %v", name, p, err)
	}
}

func statT(t *testing.T, p string) unix.Stat_t {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Lstat(p, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

// TestCopyPlantedSymlinkIsCopiedAsALinkAndNeverFollowed (AC 5): the link to /etc/shadow is
// recreated verbatim, and a link to a FIFO outside the roots proves no target is ever opened —
// opening a FIFO for reading blocks, so a follow would hang the copy.
func TestCopyPlantedSymlinkIsCopiedAsALinkAndNeverFollowed(t *testing.T) {
	f := newMoveFixture(t)
	outside := filepath.Join(f.base, "outside.fifo")
	if err := unix.Mkfifo(outside, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/shadow", f.src("shadow")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, f.src("trap")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/", f.src("rootdir")); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("copy: %v", err)
		}
	case <-time.After(20 * time.Second):
		// Unblock the reader so the goroutine ends, then fail: the link was followed.
		if fd, err := unix.Open(outside, unix.O_WRONLY|unix.O_NONBLOCK, 0); err == nil {
			errlog.Log(unix.Close(fd))
		}
		t.Fatal("copy blocked opening a symlink target: it followed the link")
	}
	for name, want := range map[string]string{"shadow": "/etc/shadow", "trap": outside, "rootdir": "/"} {
		st := statT(t, f.dst(name))
		if st.Mode&unix.S_IFMT != unix.S_IFLNK {
			t.Fatalf("%s copied as mode %o, want a symlink", name, st.Mode)
		}
		if got, err := os.Readlink(f.dst(name)); err != nil || got != want {
			t.Fatalf("%s -> %q (%v), want %q", name, got, err, want)
		}
	}
	if mism := f.verify(t); len(mism) != 0 {
		t.Fatalf("verify after copy: %v", mism)
	}
}

func TestCopySkipsDevicesFIFOsAndSocketsAndListsThem(t *testing.T) {
	f := newMoveFixture(t)
	f.write(t, "keep.txt", "data", 0o644)
	if err := unix.Mkfifo(f.src("pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mknod(f.src("null"), unix.S_IFCHR|0o644, int(unix.Mkdev(1, 3))); err != nil {
		t.Fatalf("mknod (needs CAP_MKNOD): %v", err)
	}
	l, err := net.Listen("unix", f.src("sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer errlog.Close(l)

	res := f.copy(t)
	slices.Sort(res.Skipped)
	if !slices.Equal(res.Skipped, []string{"null", "pipe", "sock"}) {
		t.Fatalf("skipped %v", res.Skipped)
	}
	for _, name := range res.Skipped {
		if _, err := os.Lstat(f.dst(name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s exists in the target (%v)", name, err)
		}
	}
	if b, err := os.ReadFile(f.dst("keep.txt")); err != nil || string(b) != "data" {
		t.Fatalf("keep.txt = %q %v", b, err)
	}
	if mism := f.verify(t); len(mism) != 0 {
		t.Fatalf("verify treats skipped entries as missing: %v", mism)
	}
}

// TestCopyMetadataRoundTrip (AC 6): xattrs, POSIX ACLs, hard links, owners, modes, mtimes and
// sparseness survive, and the verify manifest of both trees agrees.
func TestCopyMetadataRoundTrip(t *testing.T) {
	f := newMoveFixture(t)
	f.write(t, "conf/app.ini", "key=value\n", 0o640)
	if err := os.Chown(f.src("conf/app.ini"), 1234, 5678); err != nil {
		t.Fatal(err)
	}
	f.write(t, "bin/tool", "#!/bin/sh\n", 0o755)
	if err := os.Chmod(f.src("bin/tool"), 0o4755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	f.write(t, "a", "shared", 0o600)
	if err := os.Link(f.src("a"), f.src("b")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(f.src("a"), f.src("conf/c")); err != nil {
		t.Fatal(err)
	}
	sp, err := os.Create(f.src("sparse.img"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sp.WriteAt([]byte("x"), 64<<20); err != nil {
		t.Fatal(err)
	}
	if err := sp.Truncate(128 << 20); err != nil {
		t.Fatal(err)
	}
	if err := sp.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("conf/app.ini", f.src("link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Lchown(f.src("link"), 77, 88); err != nil {
		t.Fatal(err)
	}
	setXattrOrSkip(t, f.src("conf/app.ini"), "user.mcharbor", []byte("v1"))
	setXattrOrSkip(t, f.src("conf"), "user.dir", []byte("d"))
	setXattrOrSkip(t, f.src("conf/app.ini"), "system.posix_acl_access", posixACL())
	if err := os.Chown(f.src("conf"), 42, 43); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.src("conf"), 0o750); err != nil {
		t.Fatal(err)
	}
	for i, p := range []string{"conf/app.ini", "bin/tool", "a", "sparse.img", "link", "conf", "bin", "."} {
		setTimes(t, f.src(p), 1_600_000_000+int64(i))
	}

	res := f.copy(t)
	if res.Entries != 10 {
		t.Errorf("entries %d, want 10 (root, 2 dirs, 6 files and links counted per name, 1 symlink)", res.Entries)
	}
	if mism := f.verify(t); len(mism) != 0 {
		t.Fatalf("manifest round trip: %v", mism)
	}

	src, dst := statT(t, f.src("conf/app.ini")), statT(t, f.dst("conf/app.ini"))
	if dst.Uid != 1234 || dst.Gid != 5678 || dst.Mode&0o7777 != src.Mode&0o7777 || dst.Mtim != src.Mtim {
		t.Errorf("app.ini owner/mode/mtime %d:%d %o %v, source %d:%d %o %v", dst.Uid, dst.Gid, dst.Mode, dst.Mtim, src.Uid, src.Gid, src.Mode, src.Mtim)
	}
	if st := statT(t, f.dst("bin/tool")); st.Mode&0o7777 != 0o755 || !slices.Equal(res.Stripped, []string{"bin/tool"}) {
		t.Errorf("setuid tool mode %o, stripped %v: the copy must drop setuid and say so", st.Mode&0o7777, res.Stripped)
	}
	if st := statT(t, f.dst("conf")); st.Uid != 42 || st.Mode&0o7777 != 0o750 || st.Mtim != statT(t, f.src("conf")).Mtim {
		t.Errorf("conf dir %d %o %v", st.Uid, st.Mode&0o7777, st.Mtim)
	}
	if st := statT(t, f.dst(".")); st.Mtim != statT(t, f.src(".")).Mtim {
		t.Errorf("item root mtime %v, want %v", st.Mtim, statT(t, f.src(".")).Mtim)
	}
	if st := statT(t, f.dst("link")); st.Uid != 77 || st.Gid != 88 {
		t.Errorf("symlink owner %d:%d", st.Uid, st.Gid)
	}
	a, b, c := statT(t, f.dst("a")), statT(t, f.dst("b")), statT(t, f.dst("conf/c"))
	if a.Ino != b.Ino || a.Ino != c.Ino || a.Nlink != 3 {
		t.Errorf("hard links split: inodes %d %d %d nlink %d", a.Ino, b.Ino, c.Ino, a.Nlink)
	}
	if st := statT(t, f.dst("sparse.img")); st.Size != 128<<20 || st.Blocks*512 > 1<<20 {
		t.Errorf("sparse.img size %d allocated %d bytes: not sparse", st.Size, st.Blocks*512)
	}
	for _, name := range []string{"user.mcharbor", "system.posix_acl_access"} {
		want := make([]byte, 256)
		n1, err1 := unix.Getxattr(f.src("conf/app.ini"), name, want)
		got := make([]byte, 256)
		n2, err2 := unix.Getxattr(f.dst("conf/app.ini"), name, got)
		if err1 != nil || err2 != nil || !bytes.Equal(want[:n1], got[:n2]) {
			t.Errorf("xattr %s: %v %v %x vs %x", name, err1, err2, want[:n1], got[:n2])
		}
	}
}

func TestCopyRefusesAnExistingTargetAndResumesOnlyItsOwnEmptyFolder(t *testing.T) {
	f := newMoveFixture(t)
	f.write(t, "x", "1", 0o644)
	if err := os.MkdirAll(f.dst(""), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.dst("other"), []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, nil)
	if dataRootCodeOf(err) != dataRootCodeTargetExists {
		t.Fatalf("non-empty target: %v, want %s", err, dataRootCodeTargetExists)
	}
	if b, err := os.ReadFile(f.dst("other")); err != nil || string(b) != "theirs" {
		t.Fatal("a refused copy touched the existing target")
	}
	if err := os.Remove(f.dst("other")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeTargetExists {
		t.Fatalf("an empty target the item never claimed: %v, want %s", err, dataRootCodeTargetExists)
	}
	if _, err := f.m.copyItem(context.Background(), f.from, f.to, "app", true, nil, nil); err != nil {
		t.Fatalf("resuming into its own empty target: %v", err)
	}

	g := newMoveFixture(t)
	if err := os.WriteFile(g.dst(""), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.copyItem(context.Background(), g.from, g.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeTargetExists {
		t.Fatalf("a file at the target: %v", err)
	}
}

// TestCopyWithoutOpenat2 plays a kernel without openat2 (ENOSYS) and Docker's seccomp
// profile (EPERM): the per-component walk copies the same tree and still follows nothing.
func TestCopyWithoutOpenat2(t *testing.T) {
	for _, errno := range []error{unix.ENOSYS, unix.EPERM} {
		t.Run(errno.Error(), func(t *testing.T) {
			f := newMoveFixture(t)
			calls := 0
			old := dataRootOpenat2
			dataRootOpenat2 = func(int, string, *unix.OpenHow) (int, error) { calls++; return -1, errno }
			t.Cleanup(func() { dataRootOpenat2 = old })

			f.write(t, "d/file", "content", 0o644)
			if err := os.Symlink("/etc/shadow", f.src("d/shadow")); err != nil {
				t.Fatal(err)
			}
			f.copy(t)
			if calls == 0 {
				t.Fatal("openat2 was never tried")
			}
			if got, err := os.Readlink(f.dst("d/shadow")); err != nil || got != "/etc/shadow" {
				t.Fatalf("link %q %v", got, err)
			}
			if mism := f.verify(t); len(mism) != 0 {
				t.Fatal(mism)
			}

			g := newMoveFixture(t)
			if err := os.Remove(g.src("")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("/etc", g.src("")); err != nil {
				t.Fatal(err)
			}
			if _, err := g.m.copyItem(context.Background(), g.from, g.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
				t.Fatalf("symlinked item folder: %v", err)
			}
		})
	}
}

func TestCopyRefusesASymlinkedItemOrRoot(t *testing.T) {
	f := newMoveFixture(t)
	if err := os.Remove(f.src("")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", f.src("")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("symlinked item: %v", err)
	}
	if _, err := os.Lstat(f.dst("")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a refused copy created the target")
	}

	g := newMoveFixture(t)
	alias := filepath.Join(g.base, "alias")
	if err := os.Symlink(g.from, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.copyItem(context.Background(), alias, g.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("root through a symlink: %v", err)
	}
}

func TestCopyReportsProgressAndHonoursCancel(t *testing.T) {
	f := newMoveFixture(t)
	for i := 0; i < 1200; i++ {
		f.write(t, filepath.Join("many", string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('0'+i/676))), "abc", 0o644)
	}
	var frames []Progress
	res, err := f.m.copyItem(context.Background(), f.from, f.to, "app", false, nil, func(p Progress) { frames = append(frames, p) })
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) < 2 {
		t.Fatalf("%d progress frames for %d entries", len(frames), res.Entries)
	}
	for i := 1; i < len(frames); i++ {
		if frames[i].Entries < frames[i-1].Entries || frames[i].Bytes < frames[i-1].Bytes {
			t.Fatalf("progress went backwards: %+v then %+v", frames[i-1], frames[i])
		}
	}
	if last := frames[len(frames)-1]; last.Entries != res.Entries || last.Bytes != res.Bytes {
		t.Fatalf("last frame %+v, result %+v", last, res)
	}

	g := newMoveFixture(t)
	g.write(t, "x", "1", 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.m.copyItem(ctx, g.from, g.to, "app", false, nil, nil); dataRootCodeOf(err) != dataRootCodeCancelled {
		t.Fatalf("cancelled copy: %v", err)
	}
}

func TestVerifyFindsWhatTheCopyGotWrong(t *testing.T) {
	cases := map[string]func(t *testing.T, f *moveFixture){
		"content": func(t *testing.T, f *moveFixture) {
			if err := os.WriteFile(f.dst("data.bin"), []byte("hellO"), 0o644); err != nil {
				t.Fatal(err)
			}
			setTimes(t, f.dst("data.bin"), 1_600_000_000)
		},
		"xattr": func(t *testing.T, f *moveFixture) {
			setXattrOrSkip(t, f.dst("data.bin"), "user.extra", []byte("1"))
		},
		"densified sparse file": func(t *testing.T, f *moveFixture) {
			if err := os.WriteFile(f.dst("sparse.img"), make([]byte, 16<<20), 0o644); err != nil {
				t.Fatal(err)
			}
			setTimes(t, f.dst("sparse.img"), 1_600_000_001)
		},
		"extra file": func(t *testing.T, f *moveFixture) {
			if err := os.WriteFile(f.dst("zzz"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			f := newMoveFixture(t)
			f.write(t, "data.bin", "hello", 0o644)
			setTimes(t, f.src("data.bin"), 1_600_000_000)
			sp, err := os.Create(f.src("sparse.img"))
			if err != nil {
				t.Fatal(err)
			}
			if err := sp.Truncate(16 << 20); err != nil {
				t.Fatal(err)
			}
			if err := sp.Close(); err != nil {
				t.Fatal(err)
			}
			setTimes(t, f.src("sparse.img"), 1_600_000_001)
			f.copy(t)
			if mism := f.verify(t); len(mism) != 0 {
				t.Fatalf("clean copy: %v", mism)
			}
			breakIt(t, f)
			setTimes(t, f.dst("."), statT(t, f.src(".")).Mtim.Sec)
			if err := unix.UtimesNanoAt(unix.AT_FDCWD, f.dst("."), []unix.Timespec{statT(t, f.src(".")).Atim, statT(t, f.src(".")).Mtim}, 0); err != nil {
				t.Fatal(err)
			}
			if mism := f.verify(t); len(mism) == 0 {
				t.Fatalf("verify missed a %s change", name)
			}
		})
	}
}
