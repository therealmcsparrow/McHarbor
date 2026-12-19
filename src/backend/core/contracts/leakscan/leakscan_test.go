// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"testing"
)

type fakeSource string

func (f fakeSource) Kind() string { return string(f) }

func (f fakeSource) Scan(context.Context, Scope, func(Chunk) error) error { return nil }

func reset(t *testing.T) {
	t.Helper()
	saved := List()
	mu.Lock()
	sources = map[string]Source{}
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		sources = map[string]Source{}
		mu.Unlock()
		for _, s := range saved {
			Register(s)
		}
	})
}

// TestRegistryAbsenceIsValid: with nothing registered, List is empty and a nil source is ignored.
func TestRegistryAbsenceIsValid(t *testing.T) {
	reset(t)
	if got := List(); len(got) != 0 {
		t.Fatalf("empty registry listed %d sources", len(got))
	}
	Register(nil)
	if got := List(); len(got) != 0 {
		t.Fatal("a nil source was registered")
	}
}

// TestRegistryOrdersByKindAndReplaces: List is ordered by kind whatever the registration order,
// and a second registration of a kind replaces the first rather than scanning twice.
func TestRegistryOrdersByKindAndReplaces(t *testing.T) {
	reset(t)
	for _, k := range []string{KindStackEnv, KindBuildLogs, KindContainerEnv, KindCompose, KindBuildLogs} {
		Register(fakeSource(k))
	}
	got := List()
	want := []string{KindBuildLogs, KindCompose, KindContainerEnv, KindStackEnv}
	if len(got) != len(want) {
		t.Fatalf("listed %d sources, want %d", len(got), len(want))
	}
	for i, s := range got {
		if s.Kind() != want[i] {
			t.Fatalf("position %d = %s, want %s", i, s.Kind(), want[i])
		}
	}
	Unregister(KindCompose)
	if len(List()) != 3 {
		t.Fatal("unregister left the source in place")
	}
}
