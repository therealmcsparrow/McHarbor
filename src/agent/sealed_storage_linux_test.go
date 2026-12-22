// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"time"
)

// recordedHost answers commands from recorded outputs keyed by the joined command line; an
// unknown command fails, as a missing tool on the host would.
type recordedHost struct {
	// tree is the file tree setup checks: "dir", "file", "link" or "dir:name1,name2" for a folder
	// with entries; resolved maps a path to where its symlinks lead.
	tree     map[string]string
	resolved map[string]string
	out      map[string]string
	fail     map[string]bool
	files    map[string]bool
	ran      []string
	script   []string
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

type fakeTreeInfo struct {
	fs.FileInfo
	mode fs.FileMode
}

func (f fakeTreeInfo) Mode() fs.FileMode { return f.mode }
func (f fakeTreeInfo) IsDir() bool       { return f.mode.IsDir() }

type fakeDirEntry struct {
	fs.DirEntry
	name string
}

func (e fakeDirEntry) Name() string { return e.name }

func (h *recordedHost) lstat(p string) (fs.FileInfo, error) {
	kind, ok := h.tree[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	switch {
	case kind == "file":
		return fakeTreeInfo{}, nil
	case kind == "link":
		return fakeTreeInfo{mode: fs.ModeSymlink}, nil
	}
	return fakeTreeInfo{mode: fs.ModeDir}, nil
}

func (h *recordedHost) evalSymlinks(p string) (string, error) {
	if r, ok := h.resolved[p]; ok {
		return r, nil
	}
	return p, nil
}

func (h *recordedHost) readDir(p string) ([]fs.DirEntry, error) {
	_, names, _ := strings.Cut(h.tree[p], ":")
	var out []fs.DirEntry
	for _, n := range strings.Split(names, ",") {
		if n != "" {
			out = append(out, fakeDirEntry{name: n})
		}
	}
	return out, nil
}

func (h *recordedHost) host() *sealedStorageHost {
	return &sealedStorageHost{run: h.run, stat: h.stat, lstat: h.lstat, evalSymlinks: h.evalSymlinks, readDir: h.readDir,
		lock: new(sync.Mutex), kind: InstallKindNative, systemd: true}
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
		{Root: "/var/lib/docker", SizeBytes: 1 << 30},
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

// okSetup answers the setup script with success, counting runs.
func okSetup(runs *int) func(context.Context, time.Duration, string, ...string) ([]byte, bool, error) {
	return func(context.Context, time.Duration, string, ...string) ([]byte, bool, error) {
		*runs++
		return nil, false, nil
	}
}

func TestSetupRefusesASymlinkedParent(t *testing.T) {
	for _, tc := range []struct {
		name string
		root string
		tree map[string]string
		res  map[string]string
	}{
		{"var/lib is a symlink", recRoot, map[string]string{"/var/lib": "dir"}, map[string]string{"/var/lib": "/srv/lib"}},
		{"base is a symlink to docker", recRoot + "/x", map[string]string{"/var/lib/mcharbor-sealed": "link"},
			map[string]string{"/var/lib/mcharbor-sealed": "/var/lib/docker"}},
		{"nearest existing ancestor resolves elsewhere", recRoot + "/x", map[string]string{"/var/lib": "dir"}, map[string]string{"/var/lib": "/mnt/other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := 0
			h := &recordedHost{tree: tc.tree, resolved: tc.res}
			host := h.host()
			host.run = okSetup(&runs)
			got := sealedStorageAnswer(context.Background(), host, MsgSealedStorageSetup, SealedStoragePayload{Root: tc.root, SizeBytes: 1 << 30})
			if got.ErrorCode != SealedStorageErrInvalid || runs != 0 {
				t.Fatalf("setup behind a symlink: %+v runs=%d", got, runs)
			}
		})
	}
}

func TestSetupRefusesANonEmptyRootWithoutTheMarker(t *testing.T) {
	cases := []struct {
		name   string
		tree   map[string]string
		marker bool
		refuse bool
	}{
		{"fresh host", map[string]string{"/var/lib": "dir"}, false, false},
		{"empty root", map[string]string{"/var/lib": "dir", recRoot: "dir:"}, false, false},
		{"half-built, only lost+found", map[string]string{"/var/lib": "dir", recRoot: "dir:lost+found"}, false, false},
		{"set up before, marker present", map[string]string{"/var/lib": "dir", recRoot: "dir:lost+found,.mcharbor-sealed,vol1"}, true, false},
		{"someone's data, no marker", map[string]string{"/var/lib": "dir", recRoot: "dir:db.sqlite"}, false, true},
		{"root is a file", map[string]string{"/var/lib": "dir", recRoot: "file"}, false, true},
		{"root is a symlink", map[string]string{"/var/lib": "dir", recRoot: "link"}, false, true},
		{"image is a symlink", map[string]string{"/var/lib": "dir", recRoot + ".img": "link"}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs := 0
			h := &recordedHost{tree: tc.tree}
			if tc.marker {
				h.files = map[string]bool{recRoot + "/.mcharbor-sealed": true}
			}
			host := h.host()
			host.run = okSetup(&runs)
			got := sealedStorageAnswer(context.Background(), host, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30})
			if tc.refuse && (got.ErrorCode != SealedStorageErrInvalid || runs != 0) {
				t.Fatalf("want refused: %+v runs=%d", got, runs)
			}
			if !tc.refuse && (!got.OK || runs != 1) {
				t.Fatalf("want run: %+v runs=%d", got, runs)
			}
		})
	}
}

func TestSetupRefusesASecondRunWhileOneIsRunning(t *testing.T) {
	h := &recordedHost{}
	host := h.host()
	runs := 0
	host.run = okSetup(&runs)
	host.lock.Lock()
	got := sealedStorageAnswer(context.Background(), host, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30})
	if got.ErrorCode != SealedStorageErrBusy || runs != 0 {
		t.Fatalf("setup while another runs: %+v runs=%d", got, runs)
	}
	host.lock.Unlock()
	if got := sealedStorageAnswer(context.Background(), host, MsgSealedStorageSetup, SealedStoragePayload{Root: recRoot, SizeBytes: 1 << 30}); !got.OK || runs != 1 {
		t.Fatalf("setup after the first finished: %+v runs=%d", got, runs)
	}
	if !host.lock.TryLock() {
		t.Fatal("setup did not release the lock")
	}
	if newSealedStorageHost().lock != &sealedSetupLock {
		t.Fatal("the real host does not share the one process-wide setup lock")
	}
}
