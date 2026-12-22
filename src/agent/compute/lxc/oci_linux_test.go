// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package lxc

import (
	"archive/tar"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unpackOCITest unpacks the given layers (each a list of members) and returns the
// rootfs path and the finish callback's tree results.
func unpackOCITest(t *testing.T, layers ...[]member) (string, error) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for index, members := range layers {
		sub := filepath.Join(dir, "layers", string(rune('a'+index)))
		if err := os.MkdirAll(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, writeArchive(t, sub, index%2 == 0, members))
	}
	target := filepath.Join(dir, "containers", "ct1", "rootfs")
	err := UnpackOCI(context.Background(), target, shift,
		func(_ context.Context, _ string) ([]string, error) { return paths, nil },
		func(*RootTree) error { return nil })
	return target, err
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestUnpackOCIAppliesWhiteoutsAcrossLayers(t *testing.T) {
	requireRoot(t)
	root, err := unpackOCITest(t,
		[]member{
			{name: "etc/", kind: tar.TypeDir},
			{name: "etc/keep", kind: tar.TypeReg, body: "k"},
			{name: "etc/gone", kind: tar.TypeReg, body: "g"},
			{name: "var/", kind: tar.TypeDir},
			{name: "var/cache/", kind: tar.TypeDir},
			{name: "var/cache/a", kind: tar.TypeReg, body: "a"},
			{name: "var/cache/b", kind: tar.TypeReg, body: "b"},
			{name: "opt/", kind: tar.TypeDir},
			{name: "opt/tool/", kind: tar.TypeDir},
			{name: "opt/tool/bin", kind: tar.TypeReg, body: "bin"},
		},
		[]member{
			{name: "etc/.wh.gone", kind: tar.TypeReg},
			{name: "var/cache/.wh..wh..opq", kind: tar.TypeReg},
			{name: "var/cache/fresh", kind: tar.TypeReg, body: "new"},
			{name: "opt/.wh.tool", kind: tar.TypeReg},
			{name: "etc/.wh.never-existed", kind: tar.TypeReg},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(root, "etc/gone")) || !exists(filepath.Join(root, "etc/keep")) {
		t.Error("a whiteout must remove exactly the named path")
	}
	if exists(filepath.Join(root, "var/cache/a")) || exists(filepath.Join(root, "var/cache/b")) {
		t.Error("an opaque marker must clear what earlier layers left in the directory")
	}
	if !exists(filepath.Join(root, "var/cache/fresh")) {
		t.Error("an opaque marker must keep what its own layer wrote")
	}
	if exists(filepath.Join(root, "opt/tool")) {
		t.Error("a whiteout over a directory removes the whole directory")
	}
	for _, leaked := range []string{"etc/.wh.gone", "var/cache/.wh..wh..opq", "etc/.wh.never-existed"} {
		if exists(filepath.Join(root, leaked)) {
			t.Errorf("the whiteout marker %s must not be written as a file", leaked)
		}
	}
}

func TestUnpackOCIOpaqueMarkerAfterSiblingsKeepsTheLayersOwnFiles(t *testing.T) {
	requireRoot(t)
	root, err := unpackOCITest(t,
		[]member{{name: "d/", kind: tar.TypeDir}, {name: "d/old", kind: tar.TypeReg, body: "o"}},
		[]member{{name: "d/new", kind: tar.TypeReg, body: "n"}, {name: "d/.wh..wh..opq", kind: tar.TypeReg}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(root, "d/old")) || !exists(filepath.Join(root, "d/new")) {
		t.Error("a late opaque marker must remove only the earlier layers' files")
	}
}

func TestUnpackOCIRefusesUnsafeLayers(t *testing.T) {
	requireRoot(t)
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("host file"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string][][]member{
		"parent traversal member": {{{name: "../escape", kind: tar.TypeReg, body: "x"}}},
		"deep traversal member":   {{{name: "a/../../escape", kind: tar.TypeReg, body: "x"}}},
		"absolute member":         {{{name: "/escape", kind: tar.TypeReg, body: "x"}}},
		"relative symlink escape": {{{name: "etc/link", kind: tar.TypeSymlink, link: "../../../../escape"}}},
		"hard link outside":       {{{name: "x", kind: tar.TypeLink, link: "../../etc/passwd"}}},
		"whiteout traversal": {{
			{name: "d/", kind: tar.TypeDir},
			{name: "d/.wh...", kind: tar.TypeReg},
		}},
		"symlink chain that climbs above the root": {{
			{name: "a/t", kind: tar.TypeSymlink, link: "/"},
			{name: "a/s", kind: tar.TypeSymlink, link: "t/../.."},
			{name: "a/s/pwn", kind: tar.TypeReg, body: "x"},
		}},
		"whiteout through a chain that climbs above the root": {{
			{name: "a/t", kind: tar.TypeSymlink, link: "/"},
			{name: "a/s", kind: tar.TypeSymlink, link: "t/../.."},
			{name: "a/s/.wh.victim", kind: tar.TypeReg},
		}},
		"a regular file used as a directory": {{
			{name: "f", kind: tar.TypeReg, body: "x"},
			{name: "f/child", kind: tar.TypeReg, body: "y"},
		}},
	}
	for name, layers := range cases {
		t.Run(name, func(t *testing.T) {
			root, err := unpackOCITest(t, layers...)
			if !errors.Is(err, ErrUnsafeArchive) {
				t.Fatalf("UnpackOCI = %v, want ErrUnsafeArchive", err)
			}
			if exists(filepath.Dir(root)) {
				t.Fatal("a refused image left a partial rootfs behind")
			}
			if !exists(victim) {
				t.Fatal("the image deleted a file outside the rootfs")
			}
			if exists(filepath.Join(outside, "passwd")) {
				t.Fatal("the image wrote outside the rootfs")
			}
		})
	}
}

func TestUnpackOCIUsrmergeImagesUnpackAcrossLayers(t *testing.T) {
	requireRoot(t)
	root, err := unpackOCITest(t,
		[]member{
			{name: "usr/", kind: tar.TypeDir},
			{name: "usr/bin/", kind: tar.TypeDir},
			{name: "usr/bin/old", kind: tar.TypeReg, body: "o", mode: 0o755},
			{name: "bin", kind: tar.TypeSymlink, link: "usr/bin"},
			{name: "lib64", kind: tar.TypeSymlink, link: "/usr/lib64"},
		},
		[]member{
			{name: "bin/new", kind: tar.TypeReg, body: "n", mode: 0o755},
			{name: "bin/link", kind: tar.TypeLink, link: "bin/old"},
			{name: "bin/.wh.old", kind: tar.TypeReg},
			{name: "lib64/ld.so", kind: tar.TypeReg, body: "ld"},
		},
	)
	if err != nil {
		t.Fatalf("a usrmerge image must unpack: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(root, "usr/bin/new")); err != nil || string(body) != "n" {
		t.Fatalf("a write through bin/ lands in usr/bin/: %q %v", body, err)
	}
	if exists(filepath.Join(root, "usr/bin/old")) {
		t.Error("a whiteout through bin/ removes usr/bin/old")
	}
	if info, err := os.Lstat(filepath.Join(root, "bin")); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Error("bin must stay a symlink")
	}
	if body, err := os.ReadFile(filepath.Join(root, "usr/lib64/ld.so")); err != nil || string(body) != "ld" {
		t.Fatalf("an absolute link resolves against the rootfs, never the host: %q %v", body, err)
	}
	if exists("/usr/lib64/ld.so") {
		t.Fatal("a write followed an absolute symlink onto the host")
	}
}

func TestUnpackOCIConfinesWritesThroughAnAbsoluteSymlinkToTheHost(t *testing.T) {
	requireRoot(t)
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("host file"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := unpackOCITest(t,
		[]member{{name: "etc", kind: tar.TypeSymlink, link: outside}},
		[]member{
			{name: "etc/passwd", kind: tar.TypeReg, body: "root::0:0"},
			{name: "etc/.wh.victim", kind: tar.TypeReg},
			{name: "etc/.wh..wh..opq", kind: tar.TypeReg},
		},
	)
	if err != nil {
		t.Fatalf("UnpackOCI: %v", err)
	}
	if !exists(victim) || exists(filepath.Join(outside, "passwd")) {
		t.Fatal("the image touched the host through an absolute symlink")
	}
	if !exists(filepath.Join(root, outside, "passwd")) {
		t.Error("the member lands inside the rootfs, where the container would see it")
	}
}

func TestUnpackOCIRefusesSparseMembers(t *testing.T) {
	requireRoot(t)
	dir := t.TempDir()
	layer := filepath.Join(dir, "layer.tar")
	if err := os.WriteFile(layer, sparseArchive(), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "containers", "ct1", "rootfs")
	err := UnpackOCI(context.Background(), target, shift,
		func(context.Context, string) ([]string, error) { return []string{layer}, nil },
		func(*RootTree) error { return nil })
	if !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("UnpackOCI = %v, want ErrUnsafeArchive for a sparse member", err)
	}
	if exists(filepath.Dir(target)) {
		t.Fatal("a refused image left a partial rootfs behind")
	}
}

func TestUnpackOCICapsMembersPerLayerAndChargesDeclaredSize(t *testing.T) {
	requireRoot(t)
	oldMembers, oldBudget := layerMemberLimit, maxOCIUnpackedBytes
	t.Cleanup(func() { layerMemberLimit, maxOCIUnpackedBytes = oldMembers, oldBudget })

	layerMemberLimit = 2
	_, err := unpackOCITest(t, []member{
		{name: "a", kind: tar.TypeReg}, {name: "b", kind: tar.TypeReg}, {name: "c", kind: tar.TypeReg},
	})
	if !errors.Is(err, ErrUnsafeArchive) || !strings.Contains(err.Error(), "members") {
		t.Fatalf("a layer over its member cap must fail cleanly: %v", err)
	}

	layerMemberLimit = oldMembers
	maxOCIUnpackedBytes = 4 << 10
	_, err = unpackOCITest(t, []member{{name: "big", kind: tar.TypeReg, body: strings.Repeat("x", 8<<10)}})
	if !errors.Is(err, ErrUnsafeArchive) || !strings.Contains(err.Error(), "declares") {
		t.Fatalf("a file declaring more than the budget must be refused before it is copied: %v", err)
	}
}

func TestUnpackOCIKeepsTheContainerDirectoryPrivate(t *testing.T) {
	requireRoot(t)
	root, err := unpackOCITest(t, []member{{name: "bin/", kind: tar.TypeDir, mode: 0o755}})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Dir(root))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("the container directory is %o; other host users must not be able to enter it", perm)
	}
}

func TestUnpackOCIHardLinksStayInsideTheTree(t *testing.T) {
	requireRoot(t)
	root, err := unpackOCITest(t,
		[]member{{name: "bin/", kind: tar.TypeDir}, {name: "bin/busybox", kind: tar.TypeReg, body: "bb", mode: 0o755}},
		[]member{{name: "bin/sh", kind: tar.TypeLink, link: "bin/busybox"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(root, "bin/sh"))
	if err != nil || string(body) != "bb" {
		t.Fatalf("a hard link to an earlier layer's file must resolve: %q %v", body, err)
	}
}

func TestUnpackOCIEnforcesTheExpansionBudget(t *testing.T) {
	requireRoot(t)
	counted := &budgetReader{r: zeroReader{}, left: 10}
	buffer := make([]byte, 64)
	total := 0
	var err error
	for err == nil {
		var n int
		n, err = counted.Read(buffer)
		total += n
	}
	if !errors.Is(err, ErrUnsafeArchive) || total != 10 {
		t.Fatalf("read %d bytes then %v; want exactly the budget and ErrUnsafeArchive", total, err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { return len(p), nil }

func TestRootTreeNeverFollowsASymlinkOutOfTheRoot(t *testing.T) {
	requireRoot(t)
	outside := t.TempDir()
	root := t.TempDir()
	mustSymlink := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "usr/sbin"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustSymlink("/usr/sbin", "sbin")
	mustSymlink(outside, "escape")
	mustSymlink("../../../../../..", "up")
	tree := &RootTree{root: root}

	if err := tree.WriteFile("/sbin/mcharbor-test", "x", 0o755); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(root, "usr/sbin/mcharbor-test")) {
		t.Error("an absolute symlink resolves against the rootfs, not the host")
	}
	if exists("/usr/sbin/mcharbor-test") {
		t.Fatal("a write followed an absolute symlink onto the host")
	}

	for _, sneaky := range []string{"/escape/planted", "/up/../../tmp/planted", "/up/planted"} {
		hostPath, err := tree.Resolve(sneaky)
		if err != nil {
			continue
		}
		if rel, relErr := filepath.Rel(root, hostPath); relErr != nil || rel == ".." || len(rel) > 2 && rel[:3] == "../" {
			t.Errorf("Resolve(%q) = %s, which is outside the rootfs", sneaky, hostPath)
		}
	}
	if err := tree.WriteFile("/escape/planted", "x", 0o644); err == nil && exists(filepath.Join(outside, "planted")) {
		t.Fatal("a write followed a symlink out of the rootfs")
	}
}

func TestRootTreeSymlinkLoopIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("b", filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a", filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}
	tree := &RootTree{root: root}
	if _, err := tree.Resolve("/a/x"); !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("Resolve through a loop = %v, want ErrUnsafeArchive", err)
	}
	if tree.Exists("/a/x") {
		t.Error("a looping path does not exist")
	}
	if _, err := os.Lstat(filepath.Join(root, "a")); errors.Is(err, fs.ErrNotExist) {
		t.Error("fixture vanished")
	}
}
