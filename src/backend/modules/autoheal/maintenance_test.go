// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoheal

import (
	"context"
	"testing"
)

type heldEnvs map[string]bool

func (h heldEnvs) InMaintenance(_ context.Context, envID string) bool { return h[envID] }

func TestMaintenancePausesHealing(t *testing.T) {
	t.Cleanup(func() { SetMaintenanceGate(nil) })
	ctx := context.Background()
	if pausedForMaintenance(ctx, "env-1") {
		t.Fatal("with no gate installed healing is never paused")
	}
	SetMaintenanceGate(heldEnvs{"env-1": true})
	if !pausedForMaintenance(ctx, "env-1") || pausedForMaintenance(ctx, "env-2") {
		t.Fatal("only env-1 is paused")
	}
	// A paused environment returns before touching the service, which this engine does not have;
	// reaching it would panic.
	(&Engine{}).evaluateEnvironment(ctx, "env-1", "prod")
}
