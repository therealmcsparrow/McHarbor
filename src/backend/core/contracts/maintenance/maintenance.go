// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package maintenance is the contract the maintenance flag is read through: alerts,
// auto-heal and updates hold back while an environment is in maintenance, and none
// of them imports the module that owns the flag.
//
// Layer: platform.
package maintenance

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Gate says whether an environment is in maintenance.
type Gate interface {
	InMaintenance(ctx context.Context, envID string) bool
}

// Key names the gate in a module plan; the maintenance module provides it.
var Key = module.NewKey[Gate]("maintenance.gate")
