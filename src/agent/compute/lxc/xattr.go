// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package lxc

import (
	"encoding/binary"
	"strings"
)

// capXattrName is the extended attribute that holds a file's capabilities. The
// revision constants and blob sizes are shared with idremap.go.
const (
	capXattrName     = "security.capability"
	vfsCapFlagEffect = 0x000001
	vfsCapV2Len      = vfsCapV2Size
	vfsCapV3Len      = vfsCapV3Size
)

// sanitizeXattr decides what an archive's extended attribute becomes on the host.
// The agent writes as root, so a raw SCHILY.xattr.* from a registry image could set
// trusted.*, an SELinux label, an IMA/EVM value or a capability that grants the file
// real power in the init user namespace. Only two classes are safe: user.* (a plain
// label the kernel never acts on) and security.capability once it names the
// container's own root as its owner. ACLs carry raw uids and are dropped rather than
// guessed at.
func sanitizeXattr(name string, value []byte, rootUID uint32) ([]byte, bool) {
	switch {
	case strings.HasPrefix(name, "user.") && len(name) > len("user."):
		return value, true
	case name == capXattrName:
		return rewriteFileCap(value, 0, rootUID)
	}
	return nil, false
}

// rewriteFileCap rebuilds a file-capability blob so it is owned by toRoot. It accepts
// a version 2 blob, or a version 3 blob whose root id is fromRoot, and refuses
// anything else: version 1 predates the 64-bit sets, and a version 3 blob owned by
// some other id would be reinterpreted against the host's id space. toRoot 0 yields
// version 2, the form a host-root container uses; any other root yields version 3
// with that root id, so the capability only takes effect inside that container's
// user namespace.
func rewriteFileCap(value []byte, fromRoot, toRoot uint32) ([]byte, bool) {
	if len(value) < 4 {
		return nil, false
	}
	magic := binary.LittleEndian.Uint32(value)
	if magic&^uint32(vfsCapRevisionMask|vfsCapFlagEffect) != 0 {
		return nil, false
	}
	switch {
	case magic&vfsCapRevisionMask == vfsCapRevision2 && len(value) == vfsCapV2Len:
	case magic&vfsCapRevisionMask == vfsCapRevision3 && len(value) == vfsCapV3Len:
		if binary.LittleEndian.Uint32(value[vfsCapV2Len:]) != fromRoot {
			return nil, false
		}
	default:
		return nil, false
	}

	flags := magic & vfsCapFlagEffect
	if toRoot == 0 {
		out := make([]byte, vfsCapV2Len)
		copy(out, value[:vfsCapV2Len])
		binary.LittleEndian.PutUint32(out, vfsCapRevision2|flags)
		return out, true
	}
	out := make([]byte, vfsCapV3Len)
	copy(out, value[:vfsCapV2Len])
	binary.LittleEndian.PutUint32(out, vfsCapRevision3|flags)
	binary.LittleEndian.PutUint32(out[vfsCapV2Len:], toRoot)
	return out, true
}
