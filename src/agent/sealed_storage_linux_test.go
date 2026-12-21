// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

// recordedHost answers commands from recorded outputs keyed by the joined command line; an
// unknown command fails, as a missing tool on the host would.
type recordedHost struct {
	out    map[string]string
	fail   map[string]bool
	files  map[string]bool
	ran    []string
	script []string
}

func (h *recordedHost) run(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, bool, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	h.ran = append(h.ran, line)
	out, ok := h.out[line]
	if !ok || h.fail[line] {
		return []byte(out), false, errors.New("exit status 1")
	}
	return []byte(out), false, nil
}

type fakeInfo struct {
	fs.FileInfo
	dir bool
}

func (f fakeInfo) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir
	}
	return 0
}

func (h *recordedHost) stat(p string) (fs.FileInfo, error) {
	if h.files[p] {
		return fakeInfo{}, nil
	}
	return nil, fs.ErrNotExist
}

func (h *recordedHost) host() *sealedStorageHost {
	return &sealedStorageHost{run: h.run, stat: h.stat, kind: InstallKindNative, systemd: true}
}

const (
	recRoot      = "/var/lib/mcharbor-sealed"
	recTPMList   = "PATH        DEVICE      DRIVER \n/dev/tpmrm0 MSFT0101:00 tpm_crb\n"
	recNoTPMList = "PATH        DEVICE      DRIVER \n"
	recStatusOK  = "/dev/mapper/mcharbor-sealed is active and is in use.\n  type:    LUKS2\n  cipher:  aes-xts-plain64\n  keysize: 512 bits\n  device:  /dev/loop3\n  loop:    /var/lib/mcharbor-sealed.img\n  sector size:  512\n  mode:    read/write\n"
	recStatusOff = "/dev/mapper/mcharbor-sealed is inactive.\n"
	recStatusAlt = "/dev/mapper/mcharbor-sealed is active.\n  type:    LUKS2\n  device:  /dev/loop3\n  loop:    /srv/other.img\n"
	recDumpTPM   = "LUKS header information\nVersion:       \t2\n\nKeyslots:\n  1: luks2\n\tKey:        512 bits\nTokens:\n  0: systemd-tpm2\n\ttpm2-hash-pcrs:   7\n\tKeyslot:    1\nDigests:\n  0: pbkdf2\n"
	recDumpNoTPM = "LUKS header information\nVersion:       \t2\n\nKeyslots:\n  0: luks2\nTokens:\nDigests:\n  0: pbkdf2\n"
	recFindmnt   = "/dev/mapper/mcharbor-sealed /var/lib/mcharbor-sealed\n"
	recFindmntXX = "/dev/sda1 /var/lib/mcharbor-sealed\n"
	recUnit      = "var-lib-mcharbor\\x2dsealed.mount\n"
	recBefore    = "docker.service umount.target local-fs.target\n"
	recBeforeNo  = "umount.target local-fs.target\n"
)

func recCmds(tpm, status, dump, mnt, before string) map[string]string {
	return map[string]string{
		"systemd-cryptenroll --tpm2-device=list":                               tpm,
		"cryptsetup status mcharbor-sealed":                                    status,
		"cryptsetup luksDump /var/lib/mcharbor-sealed.img":                     dump,
		"findmnt -n -r -o SOURCE,TARGET --mountpoint /var/lib/mcharbor-sealed": mnt,
		"systemd-escape -p --suffix=mount /var/lib/mcharbor-sealed":            recUnit,
		"systemctl show -p Before --value var-lib-mcharbor\\x2dsealed.mount":   before,
	}
}

func TestStatusParsesCryptsetupAndFindmnt(t *testing.T) {
	marker := map[string]bool{recRoot + "/.mcharbor-sealed": true}
	cases := []struct {
		name  string
		cmds  map[string]string
		files map[string]bool
		want  SealedStoragePayload
	}{
		{"all good", recCmds(recTPMList, recStatusOK, recDumpTPM, recFindmnt, recBefore), marker,
			SealedStoragePayload{Root: recRoot, TPM2Present: true, LUKSOpen: true, TPMKeyslot: true, Mounted: true, BeforeDocker: true, Marker: true}},
		{"no tpm", recCmds(recNoTPMList, recStatusOff, "", "", recBeforeNo), nil,
			SealedStoragePayload{Root: recRoot}},
		{"closed device", recCmds(recTPMList, recStatusOff, recDumpTPM, "", recBefore), nil,
			SealedStoragePayload{Root: recRoot, TPM2Present: true, TPMKeyslot: true, BeforeDocker: true}},
		{"device backed by another image", recCmds(recTPMList, recStatusAlt, recDumpTPM, recFindmnt, recBefore), marker,
			SealedStoragePayload{Root: recRoot, TPM2Present: true, TPMKeyslot: true, Mounted: true, BeforeDocker: true, Marker: true}},
		{"password-only image", recCmds(recTPMList, recStatusOK, recDumpNoTPM, recFindmnt, recBefore), marker,
			SealedStoragePayload{Root: recRoot, TPM2Present: true, LUKSOpen: true, Mounted: true, BeforeDocker: true, Marker: true}},
		{"plain disk at the root", recCmds(recTPMList, recStatusOK, recDumpTPM, recFindmntXX, recBefore), marker,
			SealedStoragePayload{Root: recRoot, TPM2Present: true, LUKSOpen: true, TPMKeyslot: true, BeforeDocker: true, Marker: true}},
		{"mount not ordered before docker", recCmds(recTPMList, recStatusOK, recDumpTPM, recFindmnt, recBeforeNo), marker,
			SealedStoragePayload{Root: recRoot, TPM2Present: true, LUKSOpen: true, TPMKeyslot: true, Mounted: true, Marker: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &recordedHost{out: tc.cmds, files: tc.files}
			got := sealedStorageAnswer(context.Background(), h.host(), MsgSealedStorageStatus, SealedStoragePayload{Root: recRoot})
			if *got != tc.want {
				t.Fatalf("status:\n got %+v\nwant %+v", *got, tc.want)
			}
		})
	}
}

func TestSetupRefusedOnContainerisedAgent(t *testing.T) {
	h := &recordedHost{out: map[string]string{}}
	host := h.host()
	host.kind = InstallKindContainer
	for _, typ := range []string{MsgSealedStorageSetup, MsgSealedStorageStatus} {
		got := sealedStorageAnswer(context.Background(), host, typ, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30})
		if got.ErrorCode != SealedStorageErrUnsupported || got.OK {
			t.Fatalf("%s on a containerised agent: %+v, want unsupported", typ, got)
		}
	}
	if len(h.ran) != 0 {
		t.Fatalf("a containerised agent ran %v", h.ran)
	}
	noSystemd := (&recordedHost{}).host()
	noSystemd.systemd = false
	if got := sealedStorageAnswer(context.Background(), noSystemd, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30}); got.ErrorCode != SealedStorageErrUnsupported {
		t.Fatalf("setup without systemd: %+v, want unsupported", got)
	}
	if got := sealedStorageAnswer(context.Background(), nil, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30}); got.ErrorCode != SealedStorageErrUnsupported {
		t.Fatalf("setup without a host: %+v, want unsupported", got)
	}
}

func TestSetupRunsTheEmbeddedScriptWithFixedArgs(t *testing.T) {
	h := &recordedHost{out: map[string]string{}}
	host := h.host()
	var gotArgs []string
	var gotScript string
	host.run = func(_ context.Context, timeout time.Duration, name string, args ...string) ([]byte, bool, error) {
		if timeout != sealedSetupTimeout {
			t.Errorf("setup timeout %v, want %v", timeout, sealedSetupTimeout)
		}
		gotArgs = append([]string{name}, args...)
		if len(args) > 1 {
			gotScript = args[1]
		}
		return []byte("sealed storage ready"), false, nil
	}
	got := sealedStorageAnswer(context.Background(), host, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30})
	if !got.OK || got.Error != "" {
		t.Fatalf("setup: %+v", got)
	}
	want := []string{"/bin/sh", "-c", "<script>", "setup-tpm.sh", "--root", recRoot, "--size", "1073741824"}
	if len(gotArgs) != len(want) {
		t.Fatalf("argv %q, want %q", gotArgs, want)
	}
	for i := range want {
		if i == 2 {
			continue
		}
		if gotArgs[i] != want[i] {
			t.Fatalf("argv %q, want %q", gotArgs, want)
		}
	}
	if gotScript != string(sealedSetupScript) {
		t.Fatal("setup did not run the embedded script")
	}
}

func TestSetupRefusesABadRootOrSizeWithoutRunning(t *testing.T) {
	for _, req := range []SealedStoragePayload{
		{Root: "/etc/x", SizeBytes: 1 << 30},
		{Root: "/var/lib/../etc", SizeBytes: 1 << 30},
		{Root: recRoot, SizeBytes: 1},
	} {
		h := &recordedHost{out: map[string]string{}}
		got := sealedStorageAnswer(context.Background(), h.host(), MsgSealedStorageSetup, req)
		if got.ErrorCode != SealedStorageErrInvalid || len(h.ran) != 0 {
			t.Fatalf("setup %+v: %+v ran=%v, want invalid and nothing run", req, got, h.ran)
		}
	}
	h := &recordedHost{out: map[string]string{}}
	if got := sealedStorageAnswer(context.Background(), h.host(), MsgSealedStorageStatus, SealedStoragePayload{Root: "/tmp/x"}); got.ErrorCode != SealedStorageErrInvalid || len(h.ran) != 0 {
		t.Fatalf("status of /tmp/x: %+v ran=%v", got, h.ran)
	}
}

func TestSetupReportsTheScriptFailure(t *testing.T) {
	host := (&recordedHost{}).host()
	host.run = func(context.Context, time.Duration, string, ...string) ([]byte, bool, error) {
		return []byte("setup-tpm.sh: no TPM2 device found, TPM encryption is not available on this host\n"), false, errors.New("exit status 1")
	}
	got := sealedStorageAnswer(context.Background(), host, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30})
	if got.OK || !strings.Contains(got.Error, "no TPM2 device") {
		t.Fatalf("failed setup: %+v", got)
	}
}
