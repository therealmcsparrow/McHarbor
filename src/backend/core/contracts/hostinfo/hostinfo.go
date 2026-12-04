// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package hostinfo is what modules learn about the machine McHarbor runs on, decided once
// by the composition root, so no module imports the system module to ask.
//
// Layer: platform.
package hostinfo

import "github.com/therealmcsparrow/mcharbor/core/module"

// Facts is the host's shape: Native when McHarbor runs directly on its host rather than in
// a container, SelfUpdate when such an install can upgrade itself in place.
type Facts struct {
	Native     bool
	SelfUpdate bool
}

// Key names the host facts in a module plan; the composition root supplies them.
var Key = module.NewKey[Facts]("hostinfo")
