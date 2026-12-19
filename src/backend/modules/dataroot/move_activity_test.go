// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"testing"
)

func TestMovingWorkloadsListsOnlyRunningMovesOfTheEnvironment(t *testing.T) {
	_, database := newTestStore(t)
	s := NewMoveStore(database)
	ctx := context.Background()
	m, _ := mustCreateMove(t, s, newMove("env-1"), twoItems())
	mustCreateMove(t, s, newMove("env-2"), twoItems())

	got, err := s.MovingWorkloads(ctx, "env-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Kind != "stack" || got[0].Ref != "s1" || got[0].Name != "web" {
		t.Fatalf("moving workloads = %+v; want web and db of env-1's running move", got)
	}
	if err := s.SetMoveState(ctx, m.ID, MoveDone); err != nil {
		t.Fatal(err)
	}
	if got, err := s.MovingWorkloads(ctx, "env-1"); err != nil || len(got) != 0 {
		t.Fatalf("after the move ended = %+v, %v; want none", got, err)
	}
}
