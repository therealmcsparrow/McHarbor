// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

type recordingActions struct{ calls []string }

func (r *recordingActions) Start(context.Context, string, string) error {
	r.calls = append(r.calls, "start")
	return nil
}
func (r *recordingActions) Stop(context.Context, string, string) error {
	r.calls = append(r.calls, "stop")
	return nil
}
func (r *recordingActions) Remove(context.Context, string, string) error {
	r.calls = append(r.calls, "remove")
	return nil
}
func (r *recordingActions) Recreate(context.Context, string, string, docker.RecreateRequest) error {
	r.calls = append(r.calls, "recreate")
	return nil
}
func (r *recordingActions) StackUp(context.Context, string) error {
	r.calls = append(r.calls, "stackup")
	return nil
}

// TestNewActuatorRoutesEachActionToItsOwner: container actions reach the containers
// half and a stack redeploy the stacks half, never the other.
func TestNewActuatorRoutesEachActionToItsOwner(t *testing.T) {
	c, s := &recordingActions{}, &recordingActions{}
	act := NewActuator(c, s)
	ctx := context.Background()
	for _, err := range []error{
		act.Start(ctx, "e", "n"), act.Stop(ctx, "e", "n"), act.Remove(ctx, "e", "n"),
		act.Recreate(ctx, "e", "n", docker.RecreateRequest{}), act.StackUp(ctx, "web"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := len(c.calls); got != 4 || c.calls[3] != "recreate" {
		t.Fatalf("containers half saw %v, want start/stop/remove/recreate", c.calls)
	}
	if len(s.calls) != 1 || s.calls[0] != "stackup" {
		t.Fatalf("stacks half saw %v, want stackup only", s.calls)
	}
}
