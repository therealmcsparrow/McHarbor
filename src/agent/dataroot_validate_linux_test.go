// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// fixtureHost builds a fake host under a temp dir and returns the real filesystem viewed
// through it as hostRoot, the same way the helper container sees the host under /host.
func fixtureHost(t *testing.T) (string, *linuxDataRootFS) {
	t.Helper()
	root := t.TempDir()
	fsys, err := newDataRootFS(root)
	if err != nil {
		t.Fatal(err)
	}
	lfs := fsys.(*linuxDataRootFS)
	lfs.mountinfoPath = filepath.Join(root, "mountinfo.fixture")
	if err := os.WriteFile(lfs.mountinfoPath, []byte("1 0 0:1 / "+root+" rw - ext4 /dev/sda1 rw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, lfs
}

func mkdirs(t *testing.T, root string, mode os.FileMode, rel ...string) {
	t.Helper()
	for _, r := range rel {
		p := filepath.Join(root, r)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
}

func requireRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root to set ownership")
	}
}

func TestValidateLinuxPlainRootAndProbeCleanup(t *testing.T) {
	requireRoot(t)
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "srv/data")
	res := validateDataRoot(fsys, dataRootValidateOptions{InstallKind: InstallKindNative}, "/srv/data")
	if !res.OK || res.Resolved != "/srv/data" || res.FsType != "ext4" || len(res.Warnings) != 0 {
		t.Fatalf("= %+v", res)
	}
	entries, err := os.ReadDir(filepath.Join(root, "srv/data"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("the probe left %v behind (%v)", entries, err)
	}
}

func TestValidateLinuxAbsoluteSymlinkStaysInsideTheHostRoot(t *testing.T) {
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "etc/app", "srv")
	if err := os.Symlink("/etc", filepath.Join(root, "srv/link")); err != nil {
		t.Fatal(err)
	}
	res := validateDataRoot(fsys, dataRootValidateOptions{}, "/srv/link/app")
	if res.OK || res.Resolved != "/etc/app" || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("= %+v, want /etc/app denied", res)
	}
}

func TestValidateLinuxOwnershipWarnings(t *testing.T) {
	requireRoot(t)
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "srv/user", "srv/open")
	if err := os.Chown(filepath.Join(root, "srv/user"), 99, 100); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, root, 0o777, "srv/open")
	if res := validateDataRoot(fsys, dataRootValidateOptions{}, "/srv/user"); !res.OK || !hasCheck(res.Warnings, dataRootCodeNotRootOwned) {
		t.Fatalf("nobody:users root = %+v", res)
	}
	if res := validateDataRoot(fsys, dataRootValidateOptions{}, "/srv/open"); !res.OK || !hasCheck(res.Warnings, dataRootCodeWorldWritable) {
		t.Fatalf("0777 root = %+v", res)
	}
}

// TestValidateLinuxProbeRefusesASwappedComponent: the probe opens the resolved path with
// RESOLVE_NO_SYMLINKS, so a component replaced by a symlink after resolution is refused.
func TestValidateLinuxProbeRefusesASwappedComponent(t *testing.T) {
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "srv", "elsewhere/data")
	if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(root, "srv/swapped")); err != nil {
		t.Fatal(err)
	}
	// A relative link stays beneath the host root, so only RESOLVE_NO_SYMLINKS refuses it.
	if err := os.Symlink("../elsewhere", filepath.Join(root, "srv/relative")); err != nil {
		t.Fatal(err)
	}
	if err := fsys.probeWrite("/srv/relative/data"); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("probe through a relative symlink = %v, want %s", err, dataRootCodeSymlinkInPath)
	}
	err := fsys.probeWrite("/srv/swapped/data")
	if dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("probe through a symlink = %v, want %s", err, dataRootCodeSymlinkInPath)
	}
	entries, err := os.ReadDir(filepath.Join(root, "elsewhere/data"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("the probe wrote through the symlink: %v", entries)
	}
}

func TestValidateLinuxFallbackWalkRefusesASymlink(t *testing.T) {
	root, _ := fixtureHost(t)
	mkdirs(t, root, 0o755, "srv", "elsewhere/data")
	if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(root, "srv/swapped")); err != nil {
		t.Fatal(err)
	}
	rootFd, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { errlog.Close(rootFd) })
	if _, err := openDirByComponent(int(rootFd.Fd()), "srv/swapped/data"); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("fallback walk through a symlink = %v", err)
	}
	fd, err := openDirByComponent(int(rootFd.Fd()), "elsewhere/data")
	if err != nil {
		t.Fatalf("fallback walk of a plain path: %v", err)
	}
	if err := os.NewFile(uintptr(fd), "x").Close(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateLinuxMkdirBeneath(t *testing.T) {
	requireRoot(t)
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "srv/data", "outside")
	if err := fsys.mkdirBeneath("/srv/data", "app"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(root, "srv/data/app"))
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o755 {
		t.Fatalf("created %v (%v), want a 0755 directory", fi, err)
	}
	if err := fsys.mkdirBeneath("/srv/data", "app"); err != nil {
		t.Fatalf("an existing folder must be reused: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "outside"), filepath.Join(root, "srv/data/evil")); err != nil {
		t.Fatal(err)
	}
	if err := fsys.mkdirBeneath("/srv/data", "evil"); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("mkdir onto a symlink = %v", err)
	}
	if err := fsys.mkdirBeneath("/srv/data/evil", "x"); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("mkdir beneath a symlink = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "outside/x")); err == nil {
		t.Fatal("mkdir followed a symlink out of the root")
	}
	if err := os.WriteFile(filepath.Join(root, "srv/data/file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := fsys.mkdirBeneath("/srv/data", "file"); dataRootCodeOf(err) != dataRootCodeNotDirectory {
		t.Fatalf("mkdir onto a file = %v", err)
	}
}

func TestValidateLinuxHelperMountsAreHostPaths(t *testing.T) {
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "mnt/user/appdata")
	info := strings.Join([]string{
		"20 1 0:1 / / rw - overlay overlay rw",
		"21 20 0:2 / " + root + " ro - ext4 /dev/sda1 ro",
		"22 21 0:3 / " + root + "/mnt/user rw - fuse.shfs shfs rw",
	}, "\n")
	if err := os.WriteFile(fsys.mountinfoPath, []byte(info), 0o600); err != nil {
		t.Fatal(err)
	}
	res := validateDataRoot(fsys, dataRootValidateOptions{}, "/mnt/user/appdata")
	if res.FsType != "fuse.shfs" || !hasCheck(res.Warnings, dataRootCodeNetworkFS) {
		t.Fatalf("= %+v, want fuse.shfs with a network warning", res)
	}
}

// TestValidateLinuxSeccompRefusedOpenat2FallsBack: Docker's default seccomp profile answers
// openat2 with EPERM (older ones ENOSYS); either must take the per-component walk, not
// report the root as not_writable.
func TestValidateLinuxSeccompRefusedOpenat2FallsBack(t *testing.T) {
	for _, errno := range []error{unix.EPERM, unix.ENOSYS} {
		root, fsys := fixtureHost(t)
		mkdirs(t, root, 0o755, "srv/data")
		orig := dataRootOpenat2
		calls := 0
		dataRootOpenat2 = func(int, string, *unix.OpenHow) (int, error) {
			calls++
			return -1, errno
		}
		err := fsys.probeWrite("/srv/data")
		mkErr := fsys.mkdirBeneath("/srv/data", "app")
		dataRootOpenat2 = orig
		if err != nil || mkErr != nil {
			t.Fatalf("%v: probe = %v, mkdir = %v; want the fallback walk to succeed", errno, err, mkErr)
		}
		if calls == 0 {
			t.Fatalf("%v: the injected openat2 was never called", errno)
		}
		if _, err := os.Stat(filepath.Join(root, "srv/data/app")); err != nil {
			t.Fatalf("%v: mkdir did not create the folder: %v", errno, err)
		}
	}
}

// TestValidateLinuxFallbackStillRefusesSymlinksAfterEPERM: the fallback keeps the no-follow
// guarantee, so a seccomp-forced fallback is not a way around it.
func TestValidateLinuxFallbackStillRefusesSymlinksAfterEPERM(t *testing.T) {
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "srv/real")
	if err := os.Symlink("real", filepath.Join(root, "srv/data")); err != nil {
		t.Fatal(err)
	}
	orig := dataRootOpenat2
	dataRootOpenat2 = func(int, string, *unix.OpenHow) (int, error) { return -1, unix.EPERM }
	defer func() { dataRootOpenat2 = orig }()
	if err := fsys.probeWrite("/srv/data"); dataRootCodeOf(err) != dataRootCodeSymlinkInPath {
		t.Fatalf("probe through a symlink = %v, want symlink_in_path", err)
	}
}

// TestValidateLinuxWildcardDenyGlobsTheRealHost: the wildcard deny entries read the host's
// folders through hostRoot, and a symlinked folder is not descended.
func TestValidateLinuxWildcardDenyGlobsTheRealHost(t *testing.T) {
	root, fsys := fixtureHost(t)
	mkdirs(t, root, 0o755, "mnt/data", "mnt/tank/ix-applications", "share/Public", "elsewhere/Container")
	if err := os.Symlink("/elsewhere", filepath.Join(root, "share/link")); err != nil {
		t.Fatal(err)
	}
	opts := dataRootValidateOptions{InstallKind: InstallKindNative}
	for _, p := range []string{"/mnt/data", "/share/Public", "/share"} {
		if res := validateDataRoot(fsys, opts, p); hasCheck(res.Errors, dataRootCodeDeniedPath) {
			t.Errorf("%s = %+v, want no denied_path", p, res)
		}
	}
	if res := validateDataRoot(fsys, opts, "/mnt/tank"); !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("/mnt/tank above ix-applications = %+v, want denied_path", res)
	}
}
