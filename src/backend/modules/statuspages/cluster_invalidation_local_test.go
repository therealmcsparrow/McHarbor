// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// TestOwnInvalidationIsNotAppliedTwice: the bus carries this node's own invalidation out to
// the bridge, and the subscriber must leave it alone; a second local forget would abandon
// every render that started after the write for nothing.
func TestOwnInvalidationIsNotAppliedTwice(t *testing.T) {
	svc, _ := newTestService(t)
	bus := hooks.NewBus()
	if err := svc.SubscribeClusterInvalidation(bus); err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	before := svc.generation
	svc.mu.Unlock()
	svc.forget()
	if err := bus.Close(context.Background()); err != nil {
		t.Fatalf("draining the bus: %v", err)
	}
	svc.mu.Lock()
	after := svc.generation
	svc.mu.Unlock()
	if after != before+1 {
		t.Fatalf("generation moved %d times for one local write, want 1", after-before)
	}
}
