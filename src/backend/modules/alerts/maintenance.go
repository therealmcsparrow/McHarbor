// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"sync/atomic"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
)

// MaintenanceGate says whether an environment is in maintenance. Aliased to the contract so alerts never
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

// heldForMaintenance reports whether envID's alerts are suppressed right now.
func heldForMaintenance(ctx context.Context, envID string) bool {
	p := maintenanceGate.Load()
	return p != nil && envID != "" && (*p).InMaintenance(ctx, envID)
}

// holdEnvironmentState marks every stored state of envID as seen, so a held environment is
// neither evaluated nor read as "every subject recovered" by resolveMissing; its firing alerts
// stay as they were and resume when maintenance ends.
func holdEnvironmentState(ruleID, envID string, stored map[string]alertState, seen map[string]struct{}) {
	for key := range stored {
		if environmentFromStateKey(ruleID, key) == envID {
			seen[key] = struct{}{}
		}
	}
}
