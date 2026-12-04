// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"testing"
)

type heldEnvs map[string]bool

func (h heldEnvs) InMaintenance(_ context.Context, envID string) bool { return h[envID] }

func TestMaintenanceHoldsUpdatePolicies(t *testing.T) {
	t.Cleanup(func() { SetMaintenanceGate(nil) })
	r, targets, p, _ := newRunnerFixture(t, PolicyGates{}, nil)

	SetMaintenanceGate(heldEnvs{"env1": true})
	res, err := r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Updated+res.Skipped+res.Failed != 0 || len(targets.appliedIDs()) != 0 {
		t.Fatalf("an environment in maintenance must not be updated: %+v %v applied=%v", res, err, targets.appliedIDs())
	}
	if rows := historyOf(t, r, p.ID); len(rows) != 0 {
		t.Fatalf("a held run records nothing: %+v", rows)
	}

	SetMaintenanceGate(heldEnvs{})
	res, err = r.RunPolicy(context.Background(), p, "schedule")
	if err != nil || res.Updated != 1 {
		t.Fatalf("the next run after maintenance picks the container up: %+v %v", res, err)
	}
}
