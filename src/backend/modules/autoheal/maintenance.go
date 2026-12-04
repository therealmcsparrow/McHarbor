// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoheal

import (
	"context"
	"sync/atomic"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
)

// MaintenanceGate says whether an environment is in maintenance. Aliased to the contract so autoheal never
// imports the module that owns the flag; that module installs itself through SetMaintenanceGate.
type MaintenanceGate = maintc.Gate

var maintenanceGate atomic.Pointer[MaintenanceGate]

// SetMaintenanceGate installs the gate; nil removes it.
func SetMaintenanceGate(g MaintenanceGate) {
	if g == nil {
		maintenanceGate.Store(nil)
		return
	}
	maintenanceGate.Store(&g)
}

// pausedForMaintenance reports whether healing is paused for envID, so a container an operator
// stopped on purpose is not restarted under them.
func pausedForMaintenance(ctx context.Context, envID string) bool {
	p := maintenanceGate.Load()
	return p != nil && envID != "" && (*p).InMaintenance(ctx, envID)
}
