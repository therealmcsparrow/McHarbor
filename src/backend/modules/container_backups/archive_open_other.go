// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !unix

package container_backups

import "os"

// archiveOpenFlags is a plain read-only open where no FIFO can be planted at a path.
const archiveOpenFlags = os.O_RDONLY
