// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

// sealedStorageHost is what the sealed storage handler touches on the host; run and stat are
// fields so a test replays recorded command outputs instead of a real TPM.
type sealedStorageHost struct {
	run     func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, bool, error)
	stat    func(name string) (fs.FileInfo, error)
	kind    string
	systemd bool
}

// newSealedStorageHost binds the handler to the real host.
func newSealedStorageHost() *sealedStorageHost {
	_, err := os.Stat("/run/systemd/system")
	return &sealedStorageHost{run: runHostCommand, stat: os.Stat, kind: detectInstallKind(), systemd: err == nil}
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

// setup runs the embedded script under sh with only the validated root and size as arguments.
func (h *sealedStorageHost) setup(ctx context.Context, req SealedStoragePayload) *SealedStoragePayload {
	out, _, err := h.run(ctx, sealedSetupTimeout, "/bin/sh", "-c", string(sealedSetupScript), "setup-tpm.sh",
		"--root", req.Root, "--size", strconv.FormatInt(req.SizeBytes, 10))
	if err != nil {
		return &SealedStoragePayload{Root: req.Root, Error: orError(out, err)}
	}
	return &SealedStoragePayload{Root: req.Root, OK: true}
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
