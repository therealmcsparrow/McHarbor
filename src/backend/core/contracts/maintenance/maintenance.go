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

// Switch puts an environment into maintenance and takes it out for a planned job, so alerts and
// auto-heal hold back while the job stops workloads on purpose.
type Switch interface {
	// Enter starts maintenance on envID with reason, acting as actor. It reports false when the
	// environment was already in maintenance, so the caller leaves it as it found it.
	Enter(ctx context.Context, envID, reason, actor string) (bool, error)
	// Exit ends maintenance on envID; ending one that is not active is not an error.
	Exit(ctx context.Context, envID, actor string) error
}

// SwitchKey names the switch in a module plan; the maintenance module provides it.
var SwitchKey = module.NewKey[Switch]("maintenance.switch")
