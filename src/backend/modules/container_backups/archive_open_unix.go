// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build unix

package container_backups

import (
	"io/fs"
	"os"
	"syscall"
)

// archiveOpenFlags opens an archive without blocking, so a FIFO planted at the archive name returns at once
// and is refused by the regular-file check instead of hanging the request.
const archiveOpenFlags = os.O_RDONLY | syscall.O_NONBLOCK

// privateToProcess reports whether info is owned by this process's user with mode 0700, the shape
// fetchFromDestination creates; anything else in a shared temp root may have been planted.
func privateToProcess(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().Perm() == 0o700 && int(st.Uid) == os.Getuid()
}
