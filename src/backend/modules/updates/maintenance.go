// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"sync/atomic"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
)

// MaintenanceGate says whether an environment is in maintenance. Aliased to the contract so updates never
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

// heldForMaintenance reports whether container update policies are held for envID: a scheduled
// run skips its containers and the next run after maintenance picks them up.
func heldForMaintenance(ctx context.Context, envID string) bool {
	p := maintenanceGate.Load()
	return p != nil && envID != "" && (*p).InMaintenance(ctx, envID)
}
