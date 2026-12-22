// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import "io/fs"

// ownedByUsOrRoot is not checked on Windows, where access lists decide who may read the file.
func ownedByUsOrRoot(fs.FileInfo) bool { return true }
