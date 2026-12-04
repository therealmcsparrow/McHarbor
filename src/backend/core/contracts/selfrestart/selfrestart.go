// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package selfrestart is how a module puts a new database, demo mode or a restored instance
// into service: McHarbor reads its connection once, at boot, so each of those is a restart.
//
// Layer: platform.
package selfrestart

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Func restarts this McHarbor process or container and returns once the restart is underway.
type Func func(ctx context.Context) error

// Key names the restarter in a module plan; the composition root supplies it.
var Key = module.NewKey[Func]("selfrestart")
