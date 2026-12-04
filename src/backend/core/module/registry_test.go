// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func resetRegistry(t *testing.T) {
	t.Helper()
	registry.mu.Lock()
	saved, savedDup := registry.mods, registry.dup
	registry.mods, registry.dup = nil, nil
	registry.mu.Unlock()
	t.Cleanup(func() {
		registry.mu.Lock()
		registry.mods, registry.dup = saved, savedDup
		registry.mu.Unlock()
	})
}

type keyed struct {
	name     string
	provides *Key[int]
	requires *Key[int]
	optional *Key[int]
}

func (k keyed) Name() string { return k.name }

func (k keyed) Register(r Registrar) error {
	if k.provides != nil {
		Provide(r, k.provides)
		r.OnMount(func(_ context.Context, s *Scope) error { return Set(s, k.provides, 1) })
	}
	if k.requires != nil {
		Require(r, k.requires)
	}
	if k.optional != nil {
		Optional(r, k.optional)
	}
	return nil
}

func TestRegisteredIsSortedByNameWhateverTheInitOrder(t *testing.T) {
	resetRegistry(t)
	for _, n := range []string{"zeta", "alpha", "mid"} {
		Register(Declared(n))
	}
	Register(nil)
	mods, err := Registered()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range mods {
		got = append(got, m.Name())
	}
	if want := []string{"alpha", "mid", "zeta"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Registered() = %v, want %v", got, want)
	}
}

func TestRegisteringANameTwiceIsANamedError(t *testing.T) {
	resetRegistry(t)
	Register(Declared("dup"))
	Register(Declared("dup"))
	_, err := Registered()
	var dup *DuplicateError
	if !errors.As(err, &dup) || dup.Name != "dup" {
		t.Fatalf("Registered() error = %v, want a DuplicateError naming dup", err)
	}
}

func TestEmptyRegistryBootsAnEmptyHost(t *testing.T) {
	resetRegistry(t)
	mods, err := Registered()
	if err != nil || len(mods) != 0 {
		t.Fatalf("Registered() = %v, %v", mods, err)
	}
	h := NewHost()
	if err := h.Add(mods...); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// TestBootOrderComesFromTheResolver registers a consumer whose name sorts before
// its provider: the resolver, not the name order, puts the provider first.
func TestBootOrderComesFromTheResolver(t *testing.T) {
	resetRegistry(t)
	k := NewKey[int]("value")
	Register(keyed{name: "a-consumer", requires: k})
	Register(keyed{name: "b-other"})
	Register(keyed{name: "z-provider", provides: k})
	mods, err := Registered()
	if err != nil {
		t.Fatal(err)
	}
	h := NewHost()
	if err := h.Add(mods...); err != nil {
		t.Fatal(err)
	}
	infos, err := h.Describe()
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, i := range infos {
		order = append(order, i.Name)
	}
	if want := []string{"b-other", "z-provider", "a-consumer"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("boot order = %v, want %v", order, want)
	}
	if got := infos[1].Provides; !reflect.DeepEqual(got, []string{"value"}) {
		t.Fatalf("provider Provides = %v", got)
	}
	if got := infos[2].Requires; !reflect.DeepEqual(got, []string{"value"}) {
		t.Fatalf("consumer Requires = %v", got)
	}
}

func TestDescribeNamesAMissingProvider(t *testing.T) {
	k := NewKey[int]("absent")
	h := NewHost()
	if err := h.Add(keyed{name: "needs-it", requires: k}); err != nil {
		t.Fatal(err)
	}
	_, err := h.Describe()
	var miss *MissingProviderError
	if !errors.As(err, &miss) || miss.Module != "needs-it" || miss.Key != "absent" {
		t.Fatalf("Describe() error = %v, want MissingProviderError{needs-it, absent}", err)
	}
	if err := h.Boot(context.Background()); !errors.As(err, &miss) {
		t.Fatalf("Boot() error = %v, want the same named error", err)
	}
}

func TestSuppliedListsHostValues(t *testing.T) {
	h := NewHost()
	if err := Supply(h, NewKey[int]("b"), 1); err != nil {
		t.Fatal(err)
	}
	if err := Supply(h, NewKey[int]("a"), 2); err != nil {
		t.Fatal(err)
	}
	if got := h.Supplied(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("Supplied() = %v", got)
	}
}

// TestANilInterfaceValueIsSet guards a provider that sets a nil interface: the consumer
// reads the zero value, not an "undeclared" error from the failed type assertion.
func TestANilInterfaceValueIsSet(t *testing.T) {
	k := NewKey[error]("maybe-nil")
	h := NewHost()
	if err := Supply[error](h, k, nil); err != nil {
		t.Fatal(err)
	}
	got := errors.New("unset")
	var getErr error
	if err := h.Add(New("reader", func(r Registrar) error {
		Require(r, k)
		r.OnMount(func(_ context.Context, s *Scope) error {
			got, getErr = Get(s, k)
			return nil
		})
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if getErr != nil || got != nil {
		t.Fatalf("Get = %v, %v; want nil, nil", got, getErr)
	}
}
