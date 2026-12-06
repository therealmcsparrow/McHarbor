// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"io/fs"
	"math/rand"
	"path"
	"strings"
	"testing"
)

type fakeEntry struct {
	dir  bool
	link string
	uid  uint32
	mode fs.FileMode
}

// fakeDataRootFS is an in-memory host: paths are host paths, "/" always exists and is
// root-owned 0755 unless a test defines it.
type fakeDataRootFS struct {
	entries    map[string]fakeEntry
	mountList  []dataRootMount
	probeErr   error
	fsType     string
	free       int64
	statfsHook func()
	probed     []string
	listErr    error
	listed     []string
}

func newFakeDataRootFS() *fakeDataRootFS {
	return &fakeDataRootFS{
		entries: map[string]fakeEntry{"/": {dir: true, mode: 0o755}},
		fsType:  "ext4",
		free:    1 << 30,
	}
}

func (f *fakeDataRootFS) parents(p string) {
	for d := path.Dir(p); d != "/"; d = path.Dir(d) {
		if _, ok := f.entries[d]; !ok {
			f.entries[d] = fakeEntry{dir: true, mode: 0o755}
		}
	}
}

func (f *fakeDataRootFS) dir(p string, uid uint32, mode fs.FileMode) {
	f.parents(p)
	f.entries[p] = fakeEntry{dir: true, uid: uid, mode: mode}
}

func (f *fakeDataRootFS) file(p string) {
	f.parents(p)
	f.entries[p] = fakeEntry{mode: 0o644}
}

func (f *fakeDataRootFS) symlink(p, target string) {
	f.parents(p)
	f.entries[p] = fakeEntry{link: target, mode: fs.ModeSymlink | 0o777}
}

func (f *fakeDataRootFS) lstat(p string) (dataRootFileInfo, error) {
	e, ok := f.entries[p]
	if !ok {
		return dataRootFileInfo{}, nil
	}
	return dataRootFileInfo{Exists: true, Dir: e.dir, Symlink: e.link != "", UID: e.uid, Mode: e.mode}, nil
}

func (f *fakeDataRootFS) readlink(p string) (string, error) {
	e, ok := f.entries[p]
	if !ok || e.link == "" {
		return "", errors.New("not a link")
	}
	return e.link, nil
}

// readDirNames lists the direct children of dir, so the wildcard deny check can glob on disk.
func (f *fakeDataRootFS) readDirNames(dir string, limit int) ([]string, error) {
	f.listed = append(f.listed, dir)
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []string
	for p := range f.entries {
		if p != "/" && path.Dir(p) == dir {
			out = append(out, path.Base(p))
		}
	}
	if len(out) > limit {
		out = out[:limit+1]
	}
	return out, nil
}

func (f *fakeDataRootFS) probeWrite(dir string) error {
	f.probed = append(f.probed, dir)
	return f.probeErr
}

func (f *fakeDataRootFS) statfs(string) (string, int64, error) {
	if f.statfsHook != nil {
		f.statfsHook()
	}
	return f.fsType, f.free, nil
}

func (f *fakeDataRootFS) mounts() ([]dataRootMount, error) { return f.mountList, nil }

func (f *fakeDataRootFS) mkdirBeneath(root, rel string) error {
	p := path.Join(root, rel)
	if e, ok := f.entries[p]; ok {
		if e.link != "" {
			return &dataRootOpError{Code: dataRootCodeSymlinkInPath}
		}
		if !e.dir {
			return &dataRootOpError{Code: dataRootCodeNotDirectory}
		}
		return nil
	}
	f.entries[p] = fakeEntry{dir: true, mode: 0o755}
	return nil
}

func hasCheck(checks []Check, code string) bool {
	for _, c := range checks {
		if c.Code == code {
			return true
		}
	}
	return false
}

func validateFake(f *fakeDataRootFS, raw string) ValidateResult {
	return validateDataRoot(f, dataRootValidateOptions{InstallKind: InstallKindNative}, raw)
}

func TestValidateAcceptsAPlainRoot(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/srv/data", 0, 0o755)
	res := validateFake(f, "/srv/data/")
	if !res.OK || len(res.Errors) != 0 || len(res.Warnings) != 0 {
		t.Fatalf("plain root = %+v", res)
	}
	if res.Resolved != "/srv/data" || res.FsType != "ext4" || res.FreeBytes != 1<<30 || res.InstallKind != InstallKindNative {
		t.Fatalf("plain root facts = %+v", res)
	}
	if len(f.probed) != 1 || f.probed[0] != "/srv/data" {
		t.Fatalf("probe ran on %v, want the resolved root", f.probed)
	}
}

func TestValidateRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeDataRootFS)
		path  string
		code  string
	}{
		{"relative", nil, "srv/data", dataRootCodeNotAbsolute},
		{"empty", nil, "", dataRootCodeNotAbsolute},
		{"dotdot", func(f *fakeDataRootFS) { f.dir("/srv/data", 0, 0o755) }, "/srv/x/../data", dataRootCodeNotAbsolute},
		{"control char", nil, "/srv/da\x01ta", dataRootCodeInvalidPath},
		{"nul", nil, "/srv/da\x00ta", dataRootCodeInvalidPath},
		{"too long", nil, "/" + strings.Repeat("a", 512), dataRootCodeInvalidPath},
		{"slash", nil, "/", dataRootCodeDeniedPath},
		{"etc", func(f *fakeDataRootFS) { f.dir("/etc", 0, 0o755) }, "/etc", dataRootCodeDeniedPath},
		{"inside etc", func(f *fakeDataRootFS) { f.dir("/etc/x", 0, 0o755) }, "/etc/x", dataRootCodeDeniedPath},
		{"ancestor of docker", func(f *fakeDataRootFS) { f.dir("/var/lib/docker", 0, 0o755) }, "/var", dataRootCodeDeniedPath},
		{"missing", nil, "/srv/none", dataRootCodeMissing},
		{"file", func(f *fakeDataRootFS) { f.file("/srv/file") }, "/srv/file", dataRootCodeNotDirectory},
		{"symlink into etc", func(f *fakeDataRootFS) {
			f.dir("/etc/app", 0, 0o755)
			f.symlink("/srv/link", "../etc")
		}, "/srv/link/app", dataRootCodeDeniedPath},
		{"absolute symlink into var", func(f *fakeDataRootFS) {
			f.dir("/var/lib/docker", 0, 0o755)
			f.symlink("/srv/data", "/var")
		}, "/srv/data", dataRootCodeDeniedPath},
		{"symlink loop", func(f *fakeDataRootFS) {
			f.symlink("/srv/a", "/srv/b")
			f.symlink("/srv/b", "/srv/a")
		}, "/srv/a", dataRootCodeSymlinkInPath},
		{"probe hit a swapped symlink", func(f *fakeDataRootFS) {
			f.dir("/srv/data", 0, 0o755)
			f.probeErr = &dataRootOpError{Code: dataRootCodeSymlinkInPath}
		}, "/srv/data", dataRootCodeSymlinkInPath},
		{"not writable", func(f *fakeDataRootFS) {
			f.dir("/srv/data", 0, 0o755)
			f.probeErr = &dataRootOpError{Code: dataRootCodeNotWritable}
		}, "/srv/data", dataRootCodeNotWritable},
		{"truenas apps dataset", func(f *fakeDataRootFS) { f.dir("/mnt/.ix-apps/app", 0, 0o755) }, "/mnt/.ix-apps/app", dataRootCodeDeniedPath},
		{"unraid system share", func(f *fakeDataRootFS) { f.dir("/mnt/user/system", 0, 0o755) }, "/mnt/user/system", dataRootCodeDeniedPath},
		{"synology docker package", func(f *fakeDataRootFS) { f.dir("/volume2/@docker", 0, 0o755) }, "/volume2/@docker", dataRootCodeDeniedPath},
		{"proxmox local storage", func(f *fakeDataRootFS) { f.dir("/var/lib/vz/dump", 0, 0o755) }, "/var/lib/vz/dump", dataRootCodeDeniedPath},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeDataRootFS()
			if tc.setup != nil {
				tc.setup(f)
			}
			res := validateFake(f, tc.path)
			if res.OK || !hasCheck(res.Errors, tc.code) {
				t.Fatalf("%q = %+v, want refused with %s", tc.path, res, tc.code)
			}
		})
	}
}

func TestValidateRefusesTheAgentsOwnDirectories(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/var/lib/mcharbor-agent/compose", 0, 0o755)
	f.dir("/opt/agent", 0, 0o755)
	opts := dataRootValidateOptions{InstallKind: InstallKindNative, ExtraDeny: []string{"/opt/agent", "/var/lib/mcharbor-agent/compose"}}
	for _, p := range []string{"/opt/agent", "/opt", "/opt/agent/sub", "/var/lib/mcharbor-agent"} {
		if res := validateDataRoot(f, opts, p); res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
			t.Errorf("%s = %+v, want denied", p, res)
		}
	}
}

func TestValidateOwnershipProblemsAreWarnings(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeDataRootFS)
		code  string
	}{
		{"root owned by a user", func(f *fakeDataRootFS) { f.dir("/srv/data", 99, 0o755) }, dataRootCodeNotRootOwned},
		{"root world-writable", func(f *fakeDataRootFS) { f.dir("/srv/data", 0, 0o777) }, dataRootCodeWorldWritable},
		{"ancestor owned by a user", func(f *fakeDataRootFS) {
			f.dir("/srv", 1000, 0o755)
			f.dir("/srv/data", 0, 0o755)
		}, dataRootCodeAncestorUnsafe},
		{"ancestor world-writable", func(f *fakeDataRootFS) {
			f.dir("/srv", 0, 0o777)
			f.dir("/srv/data", 0, 0o755)
		}, dataRootCodeAncestorUnsafe},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeDataRootFS()
			tc.setup(f)
			res := validateFake(f, "/srv/data")
			if !res.OK || len(res.Errors) != 0 || !hasCheck(res.Warnings, tc.code) {
				t.Fatalf("= %+v, want ok with warning %s", res, tc.code)
			}
		})
	}

	f := newFakeDataRootFS()
	f.dir("/srv", 0, 0o777|fs.ModeSticky)
	f.dir("/srv/data", 0, 0o755)
	if res := validateFake(f, "/srv/data"); len(res.Warnings) != 0 {
		t.Fatalf("a sticky world-writable ancestor cannot have the root swapped, yet warned: %+v", res.Warnings)
	}
}

func TestValidateNetworkFilesystemIsAWarning(t *testing.T) {
	for _, fsType := range []string{"nfs4", "cifs", "fuse.shfs", "smb2"} {
		f := newFakeDataRootFS()
		f.dir("/mnt/user/appdata", 0, 0o755)
		f.mountList = []dataRootMount{
			{Point: "/", Root: "/", FSType: "ext4"},
			{Point: "/mnt/user", Root: "/", FSType: fsType},
		}
		res := validateFake(f, "/mnt/user/appdata")
		if !res.OK || res.FsType != fsType || !hasCheck(res.Warnings, dataRootCodeNetworkFS) {
			t.Errorf("%s = %+v, want ok with a %s warning", fsType, res, dataRootCodeNetworkFS)
		}
	}
}

func TestValidateContainerAgentNeedsAnIdenticalBind(t *testing.T) {
	cases := []struct {
		name   string
		mounts []dataRootMount
		ok     bool
	}{
		{"on the container root", []dataRootMount{{Point: "/", Root: "/", FSType: "overlay"}}, false},
		{"identical bind", []dataRootMount{{Point: "/", Root: "/", FSType: "overlay"}, {Point: "/srv/data", Root: "/srv/data", FSType: "ext4"}}, true},
		{"identical bind of a separate host filesystem", []dataRootMount{{Point: "/", Root: "/", FSType: "overlay"}, {Point: "/srv/data", Root: "/data", FSType: "xfs"}}, true},
		{"bind of a parent", []dataRootMount{{Point: "/", Root: "/", FSType: "overlay"}, {Point: "/srv", Root: "/srv", FSType: "ext4"}}, true},
		{"bind from somewhere else", []dataRootMount{{Point: "/", Root: "/", FSType: "overlay"}, {Point: "/srv/data", Root: "/mnt/disk", FSType: "ext4"}}, false},
		{"named volume", []dataRootMount{{Point: "/", Root: "/", FSType: "overlay"}, {Point: "/srv/data", Root: "/var/lib/docker/volumes/x/_data", FSType: "ext4"}}, false},
		{"no mountinfo", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeDataRootFS()
			f.dir("/srv/data", 0, 0o755)
			f.mountList = tc.mounts
			res := validateDataRoot(f, dataRootValidateOptions{InstallKind: InstallKindContainer}, "/srv/data")
			if res.OK != tc.ok || hasCheck(res.Errors, dataRootCodeNotMounted) == tc.ok {
				t.Fatalf("= %+v, want ok=%v", res, tc.ok)
			}
			if res.InstallKind != InstallKindContainer {
				t.Fatalf("installKind %q", res.InstallKind)
			}
		})
	}
}

func TestValidateDeniedPathsAreNeverTouched(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/etc", 0, 0o755)
	validateFake(f, "/etc")
	if len(f.probed) != 0 {
		t.Fatalf("a denied path was probed: %v", f.probed)
	}
}

// TestValidateDenyListProperty: any path equal to, inside or above a denied path is refused,
// and a path that is none of those is not refused by the deny list.
func TestValidateDenyListProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(20261205))
	word := func() string {
		const letters = "abcdefghijklmnopqrstuvwxyz0123456789-_."
		n := 1 + rng.Intn(10)
		b := make([]byte, n)
		for i := range b {
			b[i] = letters[rng.Intn(len(letters))]
		}
		s := string(b)
		if s == "." || s == ".." {
			return "x" + s
		}
		return s
	}
	instance := func(pattern string) string {
		return strings.ReplaceAll(pattern, "*", fmtDigits(rng.Intn(100)))
	}
	extra := []string{"/var/lib/mcharbor-agent", "/opt/agent/compose"}
	all := append(append([]string{}, dataRootDenyList...), extra...)
	for i := 0; i < 2000; i++ {
		denied := instance(all[rng.Intn(len(all))])
		inside := denied
		for n := rng.Intn(4); n > 0; n-- {
			inside = path.Join(inside, word())
		}
		above := denied
		for n := rng.Intn(strings.Count(denied, "/") + 1); n > 0; n-- {
			above = path.Dir(above)
		}
		for _, p := range []string{denied, inside, above} {
			if !dataRootDenied(p, extra) {
				t.Fatalf("%q (from denied %q) was not refused", p, denied)
			}
		}
	}
	for i := 0; i < 2000; i++ {
		p := "/srv"
		for n := 1 + rng.Intn(4); n > 0; n-- {
			p = path.Join(p, word())
		}
		if dataRootDenied(p, extra) {
			t.Fatalf("%q is unrelated to every denied path but was refused", p)
		}
	}
	for i := 0; i < 2000; i++ {
		prefixes := []string{"/mnt/pool", "/share/CACHEDEV1_DATA", "/volume1", "/var/lib/mcharbor-data", "/opt"}
		p := path.Join(prefixes[rng.Intn(len(prefixes))], "app-"+word())
		for n := rng.Intn(3); n > 0; n-- {
			p = path.Join(p, word())
		}
		if dataRootDenied(p, extra) {
			t.Fatalf("%q sits beside every glob entry but was refused", p)
		}
	}
	for i := 0; i < 500; i++ {
		dockerRoot := path.Join("/srv", word(), word()+"*[")
		deny := dataRootDockerDeny(newFakeDataRootFS(), dockerRoot)
		inside := dockerRoot
		for n := rng.Intn(3); n > 0; n-- {
			inside = path.Join(inside, word())
		}
		for _, p := range []string{dockerRoot, inside, path.Dir(dockerRoot)} {
			if !dataRootDenied(p, deny) {
				t.Fatalf("%q (Docker root %q) was not refused", p, dockerRoot)
			}
		}
		if sibling := dockerRoot + "x"; dataRootDenied(sibling, deny) {
			t.Fatalf("%q is beside the Docker root %q but was refused", sibling, dockerRoot)
		}
	}
	var wild []string
	for _, d := range dataRootDenyList {
		if dataRootHasWildcard(d) {
			wild = append(wild, d)
		}
	}
	for i := 0; i < 500; i++ {
		inst := instance(wild[rng.Intn(len(wild))])
		above := path.Dir(inst)
		for n := rng.Intn(strings.Count(above, "/")); n > 0; n-- {
			above = path.Dir(above)
		}
		if above == "/" || dataRootDenied(above, nil) && !dataRootAboveOnlyWildcards(above) {
			continue
		}
		f := newFakeDataRootFS()
		f.dir(path.Join(above, "app-"+word()), 0, 0o755)
		if dataRootDeniedOn(f, above, extra) {
			t.Fatalf("%q is above %q, which is not on disk, but was refused", above, inst)
		}
		f.dir(inst, 0, 0o755)
		for _, p := range []string{inst, above, path.Join(inst, word())} {
			if !dataRootDeniedOn(f, p, extra) {
				t.Fatalf("%q with %q on disk was not refused", p, inst)
			}
		}
	}
	for _, ok := range []string{"/srv/data", "/mnt/user/appdata", "/volume1/docker", "/opt/appdata", "/home/me/data", "/mnt/tank/mcharbor"} {
		if dataRootDenied(ok, extra) {
			t.Errorf("%s is a legitimate root but was refused", ok)
		}
	}
}

func fmtDigits(n int) string {
	const digits = "0123456789"
	if n < 10 {
		return digits[n : n+1]
	}
	return digits[n/10:n/10+1] + digits[n%10:n%10+1]
}

// TestValidateDenyListNASAndHostAdditions pins the vendor and host locations the security
// review added: Docker, app and VM stores a stack folder must never land in or above.
func TestValidateDenyListNASAndHostAdditions(t *testing.T) {
	for _, p := range []string{
		"/mnt/cache/system", "/mnt/cache/system/docker", "/mnt/cache",
		"/mnt/disk1/system", "/mnt/disk12/system/libvirt", "/mnt/disk3",
		"/mnt/user0/system", "/mnt/user0",
		"/mnt/tank/ix-applications", "/mnt/tank/ix-applications/k3s", "/mnt/tank",
		"/share/CACHEDEV1_DATA/Container", "/share/CACHEDEV1_DATA/Container/mcharbor", "/share/CACHEDEV1_DATA",
		"/volume1/@appstore", "/volume2/@appstore/ContainerManager",
		"/var/snap", "/var/snap/docker/common", "/snap", "/snap/bin",
		"/var/lib/kubelet", "/var/lib/rancher/k3s", "/var/lib/lxd", "/var/lib/incus/storage-pools",
		"/var/lib/libvirt/images", "/var/lib",
	} {
		if !dataRootDenied(p, nil) {
			t.Errorf("%s must be refused", p)
		}
	}
	for _, p := range []string{
		"/mnt/user/appdata", "/mnt/cache/appdata", "/mnt/disk1/appdata", "/mnt/tank/mcharbor",
		"/share/CACHEDEV1_DATA/Public", "/share/Public/mcharbor", "/volume1/docker", "/var/lib/mcharbor-data",
		"/srv/snap", "/opt/libvirt",
	} {
		if dataRootDenied(p, nil) {
			t.Errorf("%s is a legitimate root but was refused", p)
		}
	}
}

// TestValidateRefusesTheDockerRootDir: a daemon moved off /var/lib/docker (Unraid's docker.img
// folder, a second disk) is refused equal, inside and above, by path and by symlink.
func TestValidateRefusesTheDockerRootDir(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/srv/disk/docker/volumes", 0, 0o755)
	f.dir("/srv/disk/data", 0, 0o755)
	f.symlink("/data", "/srv/disk")
	opts := dataRootValidateOptions{InstallKind: InstallKindNative, DockerRoot: "/data/docker"}
	for _, p := range []string{"/data/docker", "/data/docker/volumes", "/data", "/srv/disk/docker/volumes", "/srv/disk"} {
		if res := validateDataRoot(f, opts, p); res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
			t.Errorf("%s = %+v, want denied_path", p, res)
		}
	}
	if res := validateDataRoot(f, opts, "/srv/disk/data"); !res.OK {
		t.Fatalf("a sibling of the Docker root was refused: %+v", res)
	}
	f.dir("/srv/docker", 0, 0o755)
	glob := dataRootValidateOptions{InstallKind: InstallKindNative, DockerRoot: "/srv/d[o]cker*"}
	if res := validateDataRoot(f, glob, "/srv/docker"); !res.OK {
		t.Fatalf("the Docker root is a literal path, not a pattern: %+v", res)
	}
}

// TestValidateWildcardDenyNeedsAMatchOnDisk: a wildcard entry refuses a root above it only when
// something matching the pattern really sits beneath that root; equal and inside stay refused
// without touching the disk, and a symlinked folder is never descended.
func TestValidateWildcardDenyNeedsAMatchOnDisk(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/mnt/data", 0, 0o755)
	f.dir("/share/Public", 0, 0o755)
	f.dir("/mnt/disk1/appdata", 0, 0o755)
	f.dir("/volume1/docker", 0, 0o755)
	for _, p := range []string{"/mnt/data", "/share/Public", "/share", "/mnt/disk1", "/volume1"} {
		if res := validateFake(f, p); !res.OK {
			t.Errorf("%s = %+v, want allowed: nothing matching a wildcard entry is beneath it", p, res)
		}
	}
	f.dir("/mnt/tank/ix-applications", 0, 0o755)
	f.dir("/share/CACHEDEV1_DATA/Container", 0, 0o755)
	f.dir("/mnt/disk2/system", 0, 0o755)
	f.dir("/volume2/@appstore", 0, 0o755)
	for _, p := range []string{"/mnt/tank", "/share/CACHEDEV1_DATA", "/share", "/mnt/disk2", "/volume2",
		"/mnt/tank/ix-applications", "/mnt/tank/ix-applications/k3s", "/mnt/pool/ix-applications"} {
		f.dir(p, 0, 0o755)
		if res := validateFake(f, p); res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
			t.Errorf("%s = %+v, want denied_path", p, res)
		}
	}
	if res := validateFake(f, "/mnt/data"); !res.OK {
		t.Fatalf("/mnt/data beside a TrueNAS pool was refused: %+v", res)
	}

	g := newFakeDataRootFS()
	g.dir("/elsewhere/Container", 0, 0o755)
	g.symlink("/share/link", "/elsewhere")
	g.dir("/share/Public", 0, 0o755)
	if res := validateFake(g, "/share"); !res.OK {
		t.Fatalf("a symlinked folder was followed into: %+v", res)
	}
	g.symlink("/share/vol/Container", "/elsewhere")
	if res := validateFake(g, "/share"); res.OK {
		t.Fatal("a matching entry that is itself a symlink must still refuse")
	}

	h := newFakeDataRootFS()
	h.dir("/share/Public", 0, 0o755)
	h.listErr = errors.New("permission denied")
	if res := validateFake(h, "/share"); res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("an unreadable folder must refuse, not pass: %+v", res)
	}
}

// TestValidateWildcardGlobIsBounded: a folder with more children than the budget refuses
// rather than walking without end.
func TestValidateWildcardGlobIsBounded(t *testing.T) {
	f := newFakeDataRootFS()
	for i := 0; i < dataRootGlobMaxEntries+5; i++ {
		f.dir("/share/d"+fmtDigits(i%100)+"x"+strings.Repeat("y", i/100), 0, 0o755)
	}
	if res := validateFake(f, "/share"); res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("an oversized folder must refuse: %+v", res)
	}
}

// dataRootAboveOnlyWildcards reports whether p is related to deny entries only by sitting above
// wildcard ones, the case the on-disk glob decides.
func dataRootAboveOnlyWildcards(p string) bool {
	for _, d := range dataRootDenyList {
		rel := dataRootRelation(p, d)
		if rel == dataRootRelNone {
			continue
		}
		if rel != dataRootRelAbove || !dataRootHasWildcard(d) {
			return false
		}
	}
	return true
}
