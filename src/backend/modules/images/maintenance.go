// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"sync/atomic"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
)

// MaintenanceGate says whether an environment is in maintenance. Aliased to the contract so images never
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

// heldForMaintenance reports whether scheduled cleanups are held for envID: a due run is recorded
// as skipped and the schedule moves to its next time.
func heldForMaintenance(ctx context.Context, envID string) bool {
	p := maintenanceGate.Load()
	return p != nil && envID != "" && (*p).InMaintenance(ctx, envID)
}
