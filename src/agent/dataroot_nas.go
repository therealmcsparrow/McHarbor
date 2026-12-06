// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// Platforms reported in the hello. The host stores the value and the UI keys its hints on
// it (the Synology "do not chmod" note), so they are wire values, not labels.
const (
	dataRootPlatformAgentEnv     = "agent-env"
	dataRootPlatformUnraid       = "unraid"
	dataRootPlatformTrueNASScale = "truenas-scale"
	dataRootPlatformSynology     = "synology"
	dataRootPlatformQNAP         = "qnap"
	dataRootPlatformProxmox      = "proxmox"
	dataRootPlatformOMV          = "openmediavault"
	dataRootPlatformDebian       = "debian"
	dataRootPlatformUbuntu       = "ubuntu"
)

// unraidDefaultAppdata is Unraid's DOCKER_APP_CONFIG_PATH default (webgui dockerconfig).
const unraidDefaultAppdata = "/mnt/user/appdata"

// nasHost is the host the detector reads: root is "/" on an agent and a temp dir in tests,
// mountinfo the text of /proc/self/mountinfo.
type nasHost struct {
	root      string
	mountinfo string
}

func (h nasHost) real(p string) string { return filepath.Join(h.root, filepath.FromSlash(p)) }

func (h nasHost) exists(p string) bool {
	_, err := os.Stat(h.real(p))
	return err == nil
}

func (h nasHost) isDir(p string) bool {
	fi, err := os.Stat(h.real(p))
	return err == nil && fi.IsDir()
}

func (h nasHost) lstat(p string) (dataRootFileInfo, error) {
	fi, err := os.Lstat(h.real(p))
	if errors.Is(err, fs.ErrNotExist) {
		return dataRootFileInfo{}, nil
	}
	if err != nil {
		return dataRootFileInfo{}, err
	}
	return dataRootFileInfo{Exists: true, Dir: fi.IsDir(), Symlink: fi.Mode()&fs.ModeSymlink != 0, Mode: fi.Mode()}, nil
}

func (h nasHost) readlink(p string) (string, error) {
	target, err := os.Readlink(h.real(p))
	return filepath.ToSlash(target), err
}

// existingDir returns p resolved inside the host when it is a directory, else "". The
// suggestion is only ever a folder that already exists (PLAN, NAS suggestion decisions).
func (h nasHost) existingDir(p string) string {
	resolved, err := resolveDataRootPath(h, path.Clean(p))
	if err != nil {
		return ""
	}
	if info, err := h.lstat(resolved); err != nil || !info.Dir {
		return ""
	}
	return resolved
}

// detectDataRootSuggestion names the platform and, where the vendor has a convention and
// the folder exists, a suggested root. NAS markers are checked before Debian, because
// TrueNAS SCALE, Proxmox and OpenMediaVault all ship /etc/debian_version.
func detectDataRootSuggestion(h nasHost) (suggested, platform string) {
	switch {
	case h.exists("/etc/unraid-version"):
		return h.unraidSuggestion(), dataRootPlatformUnraid
	case h.exists("/data/manifest.json") && h.exists("/usr/local/bin/freenas-debug"):
		return h.truenasSuggestion(), dataRootPlatformTrueNASScale
	case h.isDir("/usr/syno") || h.exists("/etc.defaults/VERSION"):
		return h.synologySuggestion(), dataRootPlatformSynology
	case h.exists("/etc/config/uLinux.conf"):
		return "", dataRootPlatformQNAP
	case h.isDir("/etc/pve") || h.exists("/usr/bin/pveversion"):
		return "", dataRootPlatformProxmox
	case h.exists("/etc/openmediavault/config.xml"):
		return "", dataRootPlatformOMV
	case h.exists("/etc/debian_version"):
		if osReleaseID(h) == "ubuntu" {
			return "", dataRootPlatformUbuntu
		}
		return "", dataRootPlatformDebian
	}
	return "", ""
}

// unraidSuggestion reads DOCKER_APP_CONFIG_PATH from /boot/config/docker.cfg, falling back
// to Unraid's default; an exclusive share resolves to its pool path.
func (h nasHost) unraidSuggestion() string {
	appdata := unraidDefaultAppdata
	if v := iniValue(h.real("/boot/config/docker.cfg"), "DOCKER_APP_CONFIG_PATH"); strings.HasPrefix(v, "/") {
		appdata = v
	}
	return h.existingDir(appdata)
}

// truenasSuggestion suggests /mnt/<apps pool>/mcharbor when that dataset exists. The pool is
// the source of the /mnt/.ix-apps mount (<pool>/ix-apps); a container agent cannot see that
// mount, so with the pool unknown a single existing /mnt/*/mcharbor is used and two are not guessed.
func (h nasHost) truenasSuggestion() string {
	for _, m := range parseDataRootMounts(h.mountinfo) {
		if m.Point == "/mnt/.ix-apps" && m.Source != "" {
			pool, _, _ := strings.Cut(m.Source, "/")
			if pool == "" || strings.HasPrefix(pool, ".") {
				return ""
			}
			return h.existingDir(path.Join("/mnt", pool, "mcharbor"))
		}
	}
	matches, err := filepath.Glob(h.real("/mnt/*/mcharbor"))
	if err != nil {
		return ""
	}
	var found []string
	for _, m := range matches {
		pool := filepath.Base(filepath.Dir(m))
		if strings.HasPrefix(pool, ".") {
			continue
		}
		if dir := h.existingDir(path.Join("/mnt", pool, "mcharbor")); dir != "" {
			found = append(found, dir)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// synologySuggestion picks the docker shared folder on the lowest-numbered volume.
func (h nasHost) synologySuggestion() string {
	matches, err := filepath.Glob(h.real("/volume*/docker"))
	if err != nil {
		return ""
	}
	type vol struct {
		n    int
		name string
	}
	var vols []vol
	for _, m := range matches {
		name := filepath.Base(filepath.Dir(m))
		n, err := strconv.Atoi(strings.TrimPrefix(name, "volume"))
		if err != nil {
			continue
		}
		vols = append(vols, vol{n, name})
	}
	sort.Slice(vols, func(i, j int) bool { return vols[i].n < vols[j].n })
	for _, v := range vols {
		if dir := h.existingDir(path.Join("/", v.name, "docker")); dir != "" {
			return dir
		}
	}
	return ""
}

// osReleaseID returns ID from /etc/os-release, unquoted and lowercased.
func osReleaseID(h nasHost) string {
	return strings.ToLower(iniValue(h.real("/etc/os-release"), "ID"))
}

// iniValue reads KEY=value or KEY="value" from a shell-style config file.
func iniValue(file, key string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer errlog.Close(f)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		return strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return ""
}

// dataRootNASDetect runs the detector on this host; it only reads files, so it is cheap
// enough to run at every connect.
func dataRootNASDetect() (string, string) {
	mountinfo, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		mountinfo = nil
	}
	return detectDataRootSuggestion(nasHost{root: "/", mountinfo: string(mountinfo)})
}
