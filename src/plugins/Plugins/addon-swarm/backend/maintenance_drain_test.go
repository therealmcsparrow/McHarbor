// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/swarm"
)

func TestClassifyDrainItem(t *testing.T) {
	cases := []struct {
		name        string
		mode        string
		otherActive int
		movable     bool
		reason      string
	}{
		{"web", "replicated", 2, true, ""},
		{"agent", "global", 3, false, "global service"},
		{"batch", "global-job", 3, false, "global service"},
		{"db", "replicated", 0, false, "No other ready"},
	}
	for _, c := range cases {
		got := classifyDrainItem(c.name, c.mode, c.otherActive)
		if got.Movable != c.movable || !strings.Contains(got.Reason, c.reason) || (got.Movable && got.Target == "") {
			t.Errorf("%s/%s with %d other nodes: %+v", c.name, c.mode, c.otherActive, got)
		}
	}
}

func TestDrainRefusalNeverLeaksTheRawError(t *testing.T) {
	raw := fmt.Errorf("rpc error: dial tcp 10.0.0.5:2377: secret-token-123: %w", ErrLastManager)
	if msg := drainRefusal(raw); !strings.Contains(msg, "last reachable manager") || strings.Contains(msg, "10.0.0.5") {
		t.Errorf("last manager: %q", msg)
	}
	if msg := drainRefusal(fmt.Errorf("dial tcp 10.0.0.5:2377: refused")); strings.Contains(msg, "10.0.0.5") {
		t.Errorf("an unknown error must not be echoed: %q", msg)
	}
}

func TestRestoreUndoesOnlyMcHarborsOwnDrain(t *testing.T) {
	// McHarbor drained an active node: it is marked, and the restore sets it back.
	spec := swarm.NodeSpec{Availability: swarm.NodeAvailabilityActive}
	if !claimDrain(&spec) || spec.Availability != swarm.NodeAvailabilityDrain || spec.Labels[drainMarkerLabel] == "" {
		t.Fatalf("draining an active node must mark it: %+v", spec)
	}
	if !releaseDrain(&spec) || spec.Availability != swarm.NodeAvailabilityActive {
		t.Fatalf("restore must set our own drain back to active: %+v", spec)
	}
	if _, ok := spec.Labels[drainMarkerLabel]; ok {
		t.Fatal("restore must remove the marker")
	}

	// An operator had already drained the node: McHarbor does not claim it, so restore leaves it.
	manual := swarm.NodeSpec{Availability: swarm.NodeAvailabilityDrain}
	if claimDrain(&manual) {
		t.Fatal("a node already in drain is not McHarbor's to claim")
	}
	if releaseDrain(&manual) || manual.Availability != swarm.NodeAvailabilityDrain {
		t.Fatalf("restore must not undo an operator's manual drain: %+v", manual)
	}

	// The operator changed the node after our drain (paused it): the marker goes, availability stays.
	paused := swarm.NodeSpec{Availability: swarm.NodeAvailabilityPause, Labels: map[string]string{drainMarkerLabel: "true"}}
	if releaseDrain(&paused) || paused.Availability != swarm.NodeAvailabilityPause {
		t.Fatalf("restore must only touch a node that is still draining: %+v", paused)
	}
}
