// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build unix

package container_backups

import (
	"os"
	"syscall"
)

// archiveOpenFlags opens an archive without blocking, so a FIFO planted at the archive name returns at once
// and is refused by the regular-file check instead of hanging the request.
const archiveOpenFlags = os.O_RDONLY | syscall.O_NONBLOCK
