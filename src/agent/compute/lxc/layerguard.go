// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package lxc

import (
	"archive/tar"
	"fmt"
	"strings"
)

// maxLayerMembers bounds how many tar members one layer may hold. A layer is
// compressed, so a few hundred kilobytes can name millions of empty files; each
// one costs an inode, a syscall burst and a slot in the whiteout bookkeeping.
const maxLayerMembers = 1_000_000

// layerMemberLimit is the cap a new guard takes; a variable only so a test can
// lower it, and nothing assigns it in production.
var layerMemberLimit = maxLayerMembers

// paxSparsePrefix starts every PAX record of a GNU sparse file.
const paxSparsePrefix = "GNU.sparse."

// refuseSparse rejects a member archive/tar would expand from a sparse map. The
// reader synthesises the holes as zero bytes that never pass through the unpack
// budget, so a few hundred bytes of archive could write terabytes of zeros.
func refuseSparse(header *tar.Header) error {
	if header.Typeflag == tar.TypeGNUSparse {
		return fmt.Errorf("%w: %s is a sparse file, which is not supported", ErrUnsafeArchive, header.Name)
	}
	for key := range header.PAXRecords {
		if strings.HasPrefix(key, paxSparsePrefix) {
			return fmt.Errorf("%w: %s is a sparse file, which is not supported", ErrUnsafeArchive, header.Name)
		}
	}
	return nil
}

// layerGuard enforces the per-layer limits that need no filesystem.
type layerGuard struct {
	limit   int
	members int
	// remaining reports how many unpacked bytes the image may still write.
	remaining func() int64
}

// newLayerGuard returns a guard with the production member cap.
func newLayerGuard(remaining func() int64) *layerGuard {
	return &layerGuard{limit: layerMemberLimit, remaining: remaining}
}

// admit counts one member and refuses it when the layer is over its member cap or
// the file declares more bytes than the budget has left, before any is copied.
func (g *layerGuard) admit(header *tar.Header) error {
	g.members++
	if g.members > g.limit {
		return fmt.Errorf("%w: the layer holds more than %d members", ErrUnsafeArchive, g.limit)
	}
	if header.Typeflag == tar.TypeReg && header.Size > g.remaining() {
		return fmt.Errorf("%w: %s declares %d bytes, past the unpack budget", ErrUnsafeArchive, header.Name, header.Size)
	}
	return nil
}
