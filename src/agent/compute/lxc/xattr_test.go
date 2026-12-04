// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package lxc

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func capBlob(revision uint32, effective bool, rootID *uint32) []byte {
	size := vfsCapV2Len
	if rootID != nil {
		size = vfsCapV3Len
	}
	blob := make([]byte, size)
	magic := revision
	if effective {
		magic |= vfsCapFlagEffect
	}
	binary.LittleEndian.PutUint32(blob, magic)
	binary.LittleEndian.PutUint32(blob[4:], 0x2000)
	binary.LittleEndian.PutUint32(blob[12:], 0x2000)
	if rootID != nil {
		binary.LittleEndian.PutUint32(blob[vfsCapV2Len:], *rootID)
	}
	return blob
}

func u32(v uint32) *uint32 { return &v }

func TestSanitizeXattrKeepsOnlyUserAndOwnedCapabilities(t *testing.T) {
	for _, dropped := range []string{
		"trusted.overlay.opaque", "trusted.foo", "security.selinux", "security.ima", "security.evm",
		"system.posix_acl_access", "system.posix_acl_default", "system.nfs4_acl", "user.", "security.SMACK64", "",
	} {
		if _, keep := sanitizeXattr(dropped, []byte("x"), 100000); keep {
			t.Errorf("%q must not reach the host", dropped)
		}
	}
	if value, keep := sanitizeXattr("user.comment", []byte("hello"), 100000); !keep || string(value) != "hello" {
		t.Errorf("user.* is kept verbatim: %q %v", value, keep)
	}
}

func TestSanitizeXattrRewritesCapabilityToTheContainersRoot(t *testing.T) {
	v2 := capBlob(vfsCapRevision2, true, nil)
	out, keep := sanitizeXattr(capXattrName, v2, 165536)
	if !keep || len(out) != vfsCapV3Len {
		t.Fatalf("a v2 capability must become v3: keep=%v len=%d", keep, len(out))
	}
	if magic := binary.LittleEndian.Uint32(out); magic != vfsCapRevision3|vfsCapFlagEffect {
		t.Errorf("magic = %#x", magic)
	}
	if root := binary.LittleEndian.Uint32(out[vfsCapV2Len:]); root != 165536 {
		t.Errorf("rootid = %d, want the container's mapped root", root)
	}
	if !bytes.Equal(out[4:vfsCapV2Len], v2[4:]) {
		t.Error("the permitted and inheritable sets must be carried unchanged")
	}

	v3zero := capBlob(vfsCapRevision3, false, u32(0))
	if out, keep := sanitizeXattr(capXattrName, v3zero, 165536); !keep || binary.LittleEndian.Uint32(out[vfsCapV2Len:]) != 165536 {
		t.Errorf("a v3 blob owned by 0 is rewritten to the container's root: %v", keep)
	}

	privileged, keep := sanitizeXattr(capXattrName, v2, 0)
	if !keep || len(privileged) != vfsCapV2Len {
		t.Errorf("a host-root container keeps a v2 blob: keep=%v len=%d", keep, len(privileged))
	}
}

func TestSanitizeXattrRefusesCapabilitiesItCannotRebind(t *testing.T) {
	cases := map[string][]byte{
		"version 1":                 append(make([]byte, 12), 0)[:12],
		"v3 owned by another id":    capBlob(vfsCapRevision3, false, u32(1000)),
		"wrong length for v2":       capBlob(vfsCapRevision2, false, u32(0)),
		"unknown flag bits":         func() []byte { b := capBlob(vfsCapRevision2, false, nil); b[0] |= 0x10; return b }(),
		"too short to hold a magic": {1, 2},
		"empty":                     nil,
	}
	binary.LittleEndian.PutUint32(cases["version 1"], 0x01000000)
	for name, blob := range cases {
		if _, keep := sanitizeXattr(capXattrName, blob, 165536); keep {
			t.Errorf("%s must be dropped", name)
		}
	}
}

func TestRewriteFileCapRebasesATemplatesOwner(t *testing.T) {
	templateRoot := uint32(100000)
	blob := capBlob(vfsCapRevision3, true, u32(templateRoot))
	out, ok := rewriteFileCap(blob, templateRoot, 0)
	if !ok || len(out) != vfsCapV2Len {
		t.Fatalf("a template's v3 blob rebases to a root-neutral v2: ok=%v len=%d", ok, len(out))
	}
	if _, ok := rewriteFileCap(capBlob(vfsCapRevision3, true, u32(7)), templateRoot, 0); ok {
		t.Error("a blob owned by a different id than the template root is dropped")
	}
}
