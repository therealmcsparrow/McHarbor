// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// TestCallSendsOnlyThePurgeRequest holds compute_purge_request to its two request fields: a
// plugin cannot add a relocation, roots or reply fields to the frame the agent acts on.
func TestCallSendsOnlyThePurgeRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tr, agent := dialFamilyAgent(t, "2026.12.02", false)

	c := filled[ComputePayload]()
	payload, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := tr.Call(ctx, "env-1", MsgComputePurgeRequest, payload, nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	var got ComputePayload
	if err := json.Unmarshal(reply, &got); err != nil || got.Purge == nil {
		t.Fatalf("reply %s: %v", reply, err)
	}

	frames := agent.raw()
	if len(frames) != 1 {
		t.Fatalf("agent saw %d frames, want 1", len(frames))
	}
	var sent map[string]json.RawMessage
	if err := json.Unmarshal(slotOf(t, frames[0], SlotCompute), &sent); err != nil {
		t.Fatal(err)
	}
	for field := range sent {
		if field != "operation" && field != "envId" && field != "purge" {
			t.Errorf("compute field %q reached the wire on a purge", field)
		}
	}
	var purge map[string]json.RawMessage
	if err := json.Unmarshal(sent["purge"], &purge); err != nil {
		t.Fatal(err)
	}
	for field := range purge {
		if field != "path" && field != "plan" {
			t.Errorf("purge field %q reached the wire", field)
		}
	}
	if string(sent["operation"]) != `"purge"` || string(purge["path"]) != `"Path"` {
		t.Errorf("operation %s path %s", sent["operation"], purge["path"])
	}
}

// TestComputePurgeTakesTheRelocateBudget: a purge re-hashes a whole old location, so it never
// runs under the quick budget a relocation plan gets.
func TestComputePurgeTakesTheRelocateBudget(t *testing.T) {
	route, ok := PluginRouteFor(MsgComputePurgeRequest)
	if !ok {
		t.Fatal("compute_purge_request is not in the ceiling")
	}
	for _, plan := range []bool{false, true} {
		got := routeTimeout(route, func(msg *WSMessage) {
			msg.Compute = &ComputePayload{Purge: &ComputePurge{Path: "/old", Plan: plan}}
		})
		if got != computeMigrateTimeout {
			t.Fatalf("plan=%v budget %s, want %s", plan, got, computeMigrateTimeout)
		}
	}
}

// TestCallRefusesAPurgeBelowTheFloor: an agent that predates compute_purge would drop it, so
// the host refuses before writing anything.
func TestCallRefusesAPurgeBelowTheFloor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tr, agent := dialFamilyAgent(t, "2026.12.01", false)
	_, err := tr.Call(ctx, "env-1", MsgComputePurgeRequest, []byte(`{"purge":{"path":"/old"}}`), nil)
	if !errors.Is(err, ErrComputeUnsupported) {
		t.Fatalf("got %v, want ErrComputeUnsupported", err)
	}
	if n := len(agent.raw()); n != 0 {
		t.Fatalf("agent saw %d frames", n)
	}
}
