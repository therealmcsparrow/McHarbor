// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !unix

package container_backups

import (
	"io/fs"
	"os"
)

// archiveOpenFlags is a plain read-only open where no FIFO can be planted at a path.
const archiveOpenFlags = os.O_RDONLY

// privateToProcess accepts any directory where the platform has no POSIX owner and mode to check.
func privateToProcess(fs.FileInfo) bool {
	return true
}
