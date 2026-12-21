// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fixed names from setup-tpm.sh and the bounds on each host command.
const (
	sealedMapperName   = "mcharbor-sealed"
	sealedMarkerName   = ".mcharbor-sealed"
	sealedQueryTimeout = 20 * time.Second
	// sealedSetupTimeout bounds the script: LUKS format, TPM enrolment, filesystem and first unlock.
	sealedSetupTimeout = 5 * time.Minute
)

// sealedSetupLock admits one setup at a time on this host: a second run could take the script's
// rebuild branch and remove the image the first is still enrolling.
var sealedSetupLock sync.Mutex

// sealedStorageHost is what the sealed storage handler touches on the host; the functions are
// fields so a test replays recorded command outputs and file trees instead of a real TPM.
type sealedStorageHost struct {
	run          func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, bool, error)
	stat         func(name string) (fs.FileInfo, error)
	lstat        func(name string) (fs.FileInfo, error)
	evalSymlinks func(name string) (string, error)
	readDir      func(name string) ([]fs.DirEntry, error)
	lock         *sync.Mutex
	kind         string
	systemd      bool
}

// newSealedStorageHost binds the handler to the real host.
func newSealedStorageHost() *sealedStorageHost {
	_, err := os.Stat("/run/systemd/system")
	return &sealedStorageHost{run: runHostCommand, stat: os.Stat, lstat: os.Lstat, evalSymlinks: filepath.EvalSymlinks,
		readDir: os.ReadDir, lock: &sealedSetupLock, kind: detectInstallKind(), systemd: err == nil}
}

// sealedStorageCapabilities advertises SealedStorageCapability on a native agent of a systemd host,
// the only place the setup script can do its work.
func sealedStorageCapabilities() []string {
	if h := newSealedStorageHost(); h.kind == InstallKindNative && h.systemd {
		return []string{SealedStorageCapability}
	}
	return nil
}

// sealedStorageReply answers one request against the real host.
func sealedStorageReply(ctx context.Context, reqType string, req SealedStoragePayload) *SealedStoragePayload {
	return sealedStorageAnswer(ctx, newSealedStorageHost(), reqType, req)
}

// sealedStorageAnswer refuses a containerised agent or a host without systemd before anything
// runs, validates the root and size, then runs the setup or reads the status.
func sealedStorageAnswer(ctx context.Context, h *sealedStorageHost, reqType string, req SealedStoragePayload) *SealedStoragePayload {
	if h == nil || h.kind != InstallKindNative {
		return sealedUnsupported(req, "sealed storage needs the native agent; a containerised agent cannot reach the host's TPM or systemd")
	}
	if !h.systemd {
		return sealedUnsupported(req, "sealed storage needs a host running systemd")
	}
	if err := validSealedRoot(req.Root); err != nil {
		return &SealedStoragePayload{Root: req.Root, ErrorCode: SealedStorageErrInvalid, Error: err.Error()}
	}
	switch reqType {
	case MsgSealedStorageSetup:
		if err := validSealedSize(req.SizeBytes); err != nil {
			return &SealedStoragePayload{Root: req.Root, ErrorCode: SealedStorageErrInvalid, Error: err.Error()}
		}
		return h.setup(ctx, req)
	case MsgSealedStorageStatus:
		return h.status(ctx, req.Root)
	}
	return &SealedStoragePayload{Root: req.Root, ErrorCode: SealedStorageErrInvalid, Error: "unknown sealed storage request"}
}

// setup runs the embedded script under sh with only the validated root and size as arguments,
// one run at a time, after checking the folders it would mount over and write into.
func (h *sealedStorageHost) setup(ctx context.Context, req SealedStoragePayload) *SealedStoragePayload {
	if !h.lock.TryLock() {
		return &SealedStoragePayload{Root: req.Root, ErrorCode: SealedStorageErrBusy, Error: "another sealed storage setup is still running on this host"}
	}
	defer h.lock.Unlock()
	if err := h.checkSetupPaths(req.Root); err != nil {
		return &SealedStoragePayload{Root: req.Root, ErrorCode: SealedStorageErrInvalid, Error: err.Error()}
	}
	out, _, err := h.run(ctx, sealedSetupTimeout, "/bin/sh", "-c", string(sealedSetupScript), "setup-tpm.sh",
		"--root", req.Root, "--size", strconv.FormatInt(req.SizeBytes, 10))
	if err != nil {
		return &SealedStoragePayload{Root: req.Root, Error: orError(out, err)}
	}
	return &SealedStoragePayload{Root: req.Root, OK: true}
}

// checkSetupPaths refuses a root the lexical check cannot see through: a symlink anywhere on the
// existing path, a root or image that is not what the script expects, and a non-empty root
// without the marker, which is someone else's data the new filesystem would hide.
func (h *sealedStorageHost) checkSetupPaths(root string) error {
	existing := path.Dir(root)
	for existing != "/" {
		if _, err := h.lstat(existing); err == nil {
			break
		}
		existing = path.Dir(existing)
	}
	resolved, err := h.evalSymlinks(existing)
	if err != nil {
		return fmt.Errorf("resolving %s: %w", existing, err)
	}
	if resolved != existing {
		return fmt.Errorf("%s resolves to %s; the sealed root may not sit behind a symlink", existing, resolved)
	}
	if fi, err := h.lstat(root + ".img"); err == nil && !fi.Mode().IsRegular() {
		return fmt.Errorf("%s.img exists and is not a regular file", root)
	}
	fi, err := h.lstat(root)
	if err != nil {
		return nil //nolint:nilerr // a root that does not exist yet is the normal first run
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s exists and is not a folder", root)
	}
	if mk, err := h.stat(path.Join(root, sealedMarkerName)); err == nil && mk.Mode().IsRegular() {
		return nil
	}
	entries, err := h.readDir(root)
	if err != nil {
		return fmt.Errorf("reading %s: %w", root, err)
	}
	for _, e := range entries {
		// lost+found is all a freshly made ext4 holds, as a half-finished run leaves it mounted.
		if e.Name() != "lost+found" {
			return fmt.Errorf("%s already holds files and no sealed storage marker; refusing to mount over it", root)
		}
	}
	return nil
}

// status reads each check from the host's own tools; a tool that fails or is missing reads as
// the check not holding, never as an error, so the answer is always a full picture.
func (h *sealedStorageHost) status(ctx context.Context, root string) *SealedStoragePayload {
	image := root + ".img"
	out := &SealedStoragePayload{Root: root}
	if b, ok := h.query(ctx, "systemd-cryptenroll", "--tpm2-device=list"); ok {
		out.TPM2Present = parseTPM2List(b)
	}
	if b, ok := h.query(ctx, "cryptsetup", "status", sealedMapperName); ok {
		out.LUKSOpen = parseCryptsetupStatus(b, image)
	}
	if b, ok := h.query(ctx, "cryptsetup", "luksDump", image); ok {
		out.TPMKeyslot = parseLuksDumpTPM2(b)
	}
	if b, ok := h.query(ctx, "findmnt", "-n", "-r", "-o", "SOURCE,TARGET", "--mountpoint", root); ok {
		out.Mounted = parseFindmnt(b, "/dev/mapper/"+sealedMapperName, root)
	}
	if b, ok := h.query(ctx, "systemd-escape", "-p", "--suffix=mount", root); ok {
		if unit := strings.TrimSpace(string(b)); unit != "" {
			if before, ok := h.query(ctx, "systemctl", "show", "-p", "Before", "--value", unit); ok {
				out.BeforeDocker = slices.Contains(strings.Fields(string(before)), "docker.service")
			}
		}
	}
	if fi, err := h.stat(path.Join(root, sealedMarkerName)); err == nil && fi.Mode().IsRegular() {
		out.Marker = true
	}
	return out
}

func (h *sealedStorageHost) query(ctx context.Context, name string, args ...string) ([]byte, bool) {
	b, _, err := h.run(ctx, sealedQueryTimeout, name, args...)
	return b, err == nil
}

// parseTPM2List reports a device row in `systemd-cryptenroll --tpm2-device=list`, which prints a
// header and one /dev/tpmrm* line per TPM 2.0 device.
func parseTPM2List(out []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if strings.HasPrefix(strings.TrimSpace(sc.Text()), "/dev/") {
			return true
		}
	}
	return false
}

// parseCryptsetupStatus reports the mapper active as LUKS2 and backed by image: a device of the
// same name opened from another file is not the sealed root.
func parseCryptsetupStatus(out []byte, image string) bool {
	var active, luks2, ours bool
	sc := bufio.NewScanner(bytes.NewReader(out))
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if first {
			active = strings.Contains(line, " is active")
			first = false
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "type":
			luks2 = strings.TrimSpace(val) == "LUKS2"
		case "loop", "device":
			if strings.TrimSpace(val) == image {
				ours = true
			}
		}
	}
	return active && luks2 && ours
}

// luksTokenTPM2 matches a token row of `cryptsetup luksDump`, such as "  0: systemd-tpm2".
var luksTokenTPM2 = regexp.MustCompile(`^\s+\d+:\s+systemd-tpm2\s*$`)

// parseLuksDumpTPM2 reports a systemd-tpm2 token in the Tokens section of a LUKS2 header dump.
func parseLuksDumpTPM2(out []byte) bool {
	inTokens := false
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			inTokens = strings.HasPrefix(line, "Tokens:")
			continue
		}
		if inTokens && luksTokenTPM2.MatchString(line) {
			return true
		}
	}
	return false
}

// parseFindmnt reports `findmnt -n -r -o SOURCE,TARGET` naming source mounted at target.
func parseFindmnt(out []byte, source, target string) bool {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && f[0] == source && f[1] == target {
			return true
		}
	}
	return false
}
