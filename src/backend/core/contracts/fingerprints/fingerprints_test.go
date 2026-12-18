// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package fingerprints_test

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
)

// TestRegistryKeepsOrderAndIsNilSafe guards the contract: counters come back in registration order,
// a nil counter is dropped, and a nil or empty Registry is a valid state with no counters.
func TestRegistryKeepsOrderAndIsNilSafe(t *testing.T) {
	var none *fingerprints.Registry
	none.Add(func(context.Context) (map[string]int, error) { return nil, nil })
	if got := none.Counters(); got != nil {
		t.Fatalf("a nil registry returned %d counters", len(got))
	}
	r := fingerprints.NewRegistry()
	if len(r.Counters()) != 0 {
		t.Fatal("a new registry is not empty")
	}
	first := func(context.Context) (map[string]int, error) { return map[string]int{"a.b": 1}, nil }
	second := func(context.Context) (map[string]int, error) { return map[string]int{"c.d": 2}, nil }
	r.Add(first)
	r.Add(nil)
	r.Add(second)
	got := r.Counters()
	if len(got) != 2 {
		t.Fatalf("%d counters, want 2", len(got))
	}
	a, errA := got[0](context.Background())
	b, errB := got[1](context.Background())
	if errA != nil || errB != nil || a["a.b"] != 1 || b["c.d"] != 2 {
		t.Fatalf("order lost: %v %v", a, b)
	}
	got[0] = nil
	if r.Counters()[0] == nil {
		t.Fatal("Counters returned the registry's own slice")
	}
}

// TestMoversKeepOrderAndAreNilSafe guards the second half of the contract the same way: movers come
// back in registration order, a nil mover is dropped, and a nil Registry has none.
func TestMoversKeepOrderAndAreNilSafe(t *testing.T) {
	var none *fingerprints.Registry
	none.AddMover(func(context.Context) (int, error) { return 1, nil })
	if got := none.Movers(); got != nil {
		t.Fatalf("a nil registry returned %d movers", len(got))
	}
	r := fingerprints.NewRegistry()
	if len(r.Movers()) != 0 {
		t.Fatal("a new registry has movers")
	}
	r.AddMover(func(context.Context) (int, error) { return 1, nil })
	r.AddMover(nil)
	r.AddMover(func(context.Context) (int, error) { return 2, nil })
	got := r.Movers()
	if len(got) != 2 {
		t.Fatalf("%d movers, want 2", len(got))
	}
	a, errA := got[0](context.Background())
	b, errB := got[1](context.Background())
	if errA != nil || errB != nil || a != 1 || b != 2 {
		t.Fatalf("order lost: %d %d (%v %v)", a, b, errA, errB)
	}
	got[0] = nil
	if r.Movers()[0] == nil {
		t.Fatal("Movers returned the registry's own slice")
	}
}
