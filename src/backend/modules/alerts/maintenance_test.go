// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"testing"
)

type heldEnvs map[string]bool

func (h heldEnvs) InMaintenance(_ context.Context, envID string) bool { return h[envID] }

func TestMaintenanceHoldsOnlyThatEnvironmentsAlerts(t *testing.T) {
	t.Cleanup(func() { SetMaintenanceGate(nil) })
	ctx := context.Background()
	if heldForMaintenance(ctx, "env-1") {
		t.Fatal("with no gate installed nothing is held")
	}
	SetMaintenanceGate(heldEnvs{"env-1": true})
	if !heldForMaintenance(ctx, "env-1") || heldForMaintenance(ctx, "env-2") || heldForMaintenance(ctx, "") {
		t.Fatal("only env-1 is held, and host-wide rules (no environment) never are")
	}

	stored := map[string]alertState{
		stateKey("rule", "env-1", "web"): {Active: true},
		stateKey("rule", "env-2", "db"):  {Active: true},
	}
	seen := map[string]struct{}{}
	holdEnvironmentState("rule", "env-1", stored, seen)
	if _, ok := seen[stateKey("rule", "env-1", "web")]; !ok {
		t.Fatal("a held environment's firing state must be marked seen, or resolveMissing would send a recovery")
	}
	if _, ok := seen[stateKey("rule", "env-2", "db")]; ok {
		t.Fatal("another environment's state must be left to the normal evaluation")
	}
}
