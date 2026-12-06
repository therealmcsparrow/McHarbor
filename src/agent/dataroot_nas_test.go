// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// nasFixture is a fake host under a temp dir; nothing here reads the real host.
type nasFixture struct {
	t    *testing.T
	root string
}

func newNasFixture(t *testing.T) *nasFixture { return &nasFixture{t: t, root: t.TempDir()} }

func (n *nasFixture) real(p string) string { return filepath.Join(n.root, filepath.FromSlash(p)) }

func (n *nasFixture) dir(p string) *nasFixture {
	n.t.Helper()
	if err := os.MkdirAll(n.real(p), 0o755); err != nil {
		n.t.Fatal(err)
	}
	return n
}

func (n *nasFixture) file(p, content string) *nasFixture {
	n.t.Helper()
	n.dir(filepath.ToSlash(filepath.Dir(p)))
	if err := os.WriteFile(n.real(p), []byte(content), 0o644); err != nil {
		n.t.Fatal(err)
	}
	return n
}

func (n *nasFixture) symlink(p, target string) *nasFixture {
	n.t.Helper()
	n.dir(filepath.ToSlash(filepath.Dir(p)))
	if err := os.Symlink(target, n.real(p)); err != nil {
		n.t.Skipf("symlinks unavailable here: %v", err)
	}
	return n
}

func (n *nasFixture) detect(mountinfo string) (string, string) {
	return detectDataRootSuggestion(nasHost{root: n.root, mountinfo: mountinfo})
}

func TestNasUnraid(t *testing.T) {
	n := newNasFixture(t).file("/etc/unraid-version", `version="6.12.10"`+"\n").dir("/mnt/user/appdata")
	if s, p := n.detect(""); p != dataRootPlatformUnraid || s != "/mnt/user/appdata" {
		t.Fatalf("default appdata = %q %q", s, p)
	}

	n = newNasFixture(t).file("/etc/unraid-version", `version="6.12.10"`).
		file("/boot/config/docker.cfg", "DOCKER_ENABLED=\"yes\"\nDOCKER_APP_CONFIG_PATH=\"/mnt/cache/apps/\"\n").
		dir("/mnt/cache/apps")
	if s, p := n.detect(""); p != dataRootPlatformUnraid || s != "/mnt/cache/apps" {
		t.Fatalf("docker.cfg appdata = %q %q", s, p)
	}

	n = newNasFixture(t).file("/etc/unraid-version", `version="6.12.10"`)
	if s, p := n.detect(""); p != dataRootPlatformUnraid || s != "" {
		t.Fatalf("missing appdata must report the platform only, got %q %q", s, p)
	}
}

func TestNasUnraidExclusiveShareStoresTheResolvedPath(t *testing.T) {
	n := newNasFixture(t).file("/etc/unraid-version", `version="6.12.10"`).dir("/mnt/cache/appdata").
		symlink("/mnt/user/appdata", "/mnt/cache/appdata")
	if s, _ := n.detect(""); s != "/mnt/cache/appdata" {
		t.Fatalf("an exclusive share must be suggested resolved, got %q", s)
	}
}

func TestNasTrueNASScale(t *testing.T) {
	scale := func() *nasFixture {
		return newNasFixture(t).file("/data/manifest.json", `{"version":"25.04.0"}`).file("/usr/local/bin/freenas-debug", "")
	}
	mountinfo := "1 0 0:1 / / rw - zfs boot-pool/ROOT rw\n" +
		"2 1 0:2 / /mnt/.ix-apps rw - zfs tank/ix-apps rw\n"

	n := scale().dir("/mnt/tank/mcharbor")
	if s, p := n.detect(mountinfo); p != dataRootPlatformTrueNASScale || s != "/mnt/tank/mcharbor" {
		t.Fatalf("apps pool dataset = %q %q", s, p)
	}
	n = scale()
	if s, p := n.detect(mountinfo); p != dataRootPlatformTrueNASScale || s != "" {
		t.Fatalf("no dataset yet must report the platform only, got %q %q", s, p)
	}
	n = scale().dir("/mnt/tank/mcharbor").dir("/mnt/other/mcharbor")
	if s, _ := n.detect(mountinfo); s != "/mnt/tank/mcharbor" {
		t.Fatalf("the apps pool must win over another pool, got %q", s)
	}
	n = scale().dir("/mnt/other/mcharbor")
	if s, _ := n.detect(""); s != "/mnt/other/mcharbor" {
		t.Fatalf("with the apps pool unknown, the one existing dataset is suggested, got %q", s)
	}
	n = scale().dir("/mnt/a/mcharbor").dir("/mnt/b/mcharbor")
	if s, _ := n.detect(""); s != "" {
		t.Fatalf("two candidate pools and no apps pool must not guess, got %q", s)
	}
	if _, p := newNasFixture(t).file("/data/manifest.json", "{}").file("/etc/debian_version", "12").detect(""); p == dataRootPlatformTrueNASScale {
		t.Fatal("manifest.json alone is not TrueNAS SCALE")
	}
}

func TestNasSynology(t *testing.T) {
	n := newNasFixture(t).file("/etc.defaults/VERSION", "productversion=\"7.2.1\"\n").dir("/volume2/docker").dir("/volume10/docker")
	if s, p := n.detect(""); p != dataRootPlatformSynology || s != "/volume2/docker" {
		t.Fatalf("synology = %q %q", s, p)
	}
	n = newNasFixture(t).dir("/usr/syno").dir("/volume1/data")
	if s, p := n.detect(""); p != dataRootPlatformSynology || s != "" {
		t.Fatalf("synology without a docker share = %q %q", s, p)
	}
}

func TestNasPlatformOnly(t *testing.T) {
	cases := []struct {
		name     string
		build    func(*nasFixture)
		platform string
	}{
		{"qnap", func(n *nasFixture) { n.file("/etc/config/uLinux.conf", "").dir("/share/Container") }, dataRootPlatformQNAP},
		{"proxmox dir", func(n *nasFixture) { n.dir("/etc/pve").file("/etc/debian_version", "12") }, dataRootPlatformProxmox},
		{"proxmox binary", func(n *nasFixture) { n.file("/usr/bin/pveversion", "").file("/etc/debian_version", "12") }, dataRootPlatformProxmox},
		{"omv", func(n *nasFixture) {
			n.file("/etc/openmediavault/config.xml", "<config/>").file("/etc/debian_version", "12")
		}, dataRootPlatformOMV},
		{"debian", func(n *nasFixture) { n.file("/etc/debian_version", "12").file("/etc/os-release", "ID=debian\n") }, dataRootPlatformDebian},
		{"ubuntu", func(n *nasFixture) {
			n.file("/etc/debian_version", "trixie/sid").file("/etc/os-release", "NAME=\"Ubuntu\"\nID=ubuntu\n")
		}, dataRootPlatformUbuntu},
		{"unknown", func(*nasFixture) {}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := newNasFixture(t)
			tc.build(n)
			s, p := n.detect("")
			if p != tc.platform || s != "" {
				t.Fatalf("= %q %q, want platform %q and no suggestion", s, p, tc.platform)
			}
		})
	}
}
