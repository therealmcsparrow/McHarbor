// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot_test

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

type stubResolver struct {
	root     dataroot.Root
	err      error
	released map[string]bool
}

func (s stubResolver) Root(context.Context, string) (dataroot.Root, error) { return s.root, s.err }
func (s stubResolver) Allocate(_ context.Context, _ string, a dataroot.Allocation) (string, error) {
	return s.root.Path + "/" + a.Name, s.err
}

func (s stubResolver) Release(_ context.Context, _ string, kind, name string) error {
	if s.err != nil {
		return s.err
	}
	s.released[kind+"/"+name] = true
	return nil
}

func TestReleaseInIsNilSafeAndIdempotent(t *testing.T) {
	if err := dataroot.ReleaseIn(t.Context(), nil, "env-1", "container", "web"); err != nil {
		t.Fatalf("a nil resolver must release nothing without error, got %v", err)
	}
	s := stubResolver{released: map[string]bool{}}
	for range 2 {
		if err := dataroot.ReleaseIn(t.Context(), s, "env-1", "container", "web"); err != nil {
			t.Fatalf("release must be repeatable, got %v", err)
		}
	}
	if !s.released["container/web"] || len(s.released) != 1 {
		t.Fatalf("released %v, want only container/web", s.released)
	}
	boom := errors.New("boom")
	if err := dataroot.ReleaseIn(t.Context(), stubResolver{err: boom}, "env-1", "container", "web"); !errors.Is(err, boom) {
		t.Fatalf("a resolver error must surface, got %v", err)
	}
}

func TestRootOfNilResolverMeansNoRoot(t *testing.T) {
	got, err := dataroot.RootOf(t.Context(), nil, "env-1")
	if err != nil || got.Set || got.Path != "" {
		t.Fatalf("nil resolver must mean no root, got %+v, %v", got, err)
	}
	if p, ok, err := dataroot.AllocateIn(t.Context(), nil, "env-1", dataroot.Allocation{Name: "x"}); p != "" || ok || err != nil {
		t.Fatalf("nil resolver must allocate nothing, got %q %v %v", p, ok, err)
	}
}

func TestRootOfPassesTheResolverThrough(t *testing.T) {
	want := dataroot.Root{Path: "/srv/data", Set: true, GraceHours: 24}
	got, err := dataroot.RootOf(t.Context(), stubResolver{root: want}, "env-1")
	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
	boom := errors.New("boom")
	if _, err := dataroot.RootOf(t.Context(), stubResolver{err: boom}, "env-1"); !errors.Is(err, boom) {
		t.Fatalf("a resolver error must surface, got %v", err)
	}
	p, ok, err := dataroot.AllocateIn(t.Context(), stubResolver{root: want}, "env-1", dataroot.Allocation{Name: "web"})
	if err != nil || !ok || p != "/srv/data/web" {
		t.Fatalf("got %q %v %v", p, ok, err)
	}
	if p, ok, err := dataroot.AllocateIn(t.Context(), stubResolver{}, "env-1", dataroot.Allocation{Name: "web"}); err != nil || ok || p != "" {
		t.Fatalf("an unset root must allocate nothing, got %q %v", p, ok)
	}
}

func TestChangedEventKeepsPublishOrder(t *testing.T) {
	bus := hooks.NewBus(hooks.WithWorkers(1))
	var got []string
	done := make(chan struct{})
	unsub, err := hooks.Subscribe(bus, dataroot.ChangedEvent, func(_ context.Context, c dataroot.Changed) {
		got = append(got, c.DataRoot)
		if len(got) == 3 {
			close(done)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer unsub()
	for _, r := range []string{"/srv/a", "/srv/b", ""} {
		if !hooks.Publish(bus, dataroot.ChangedEvent, dataroot.Changed{EnvironmentID: "e", DataRoot: r, Reason: "set"}) {
			t.Fatal("publish refused")
		}
	}
	<-done
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got[0] != "/srv/a" || got[1] != "/srv/b" || got[2] != "" {
		t.Fatalf("events out of order: %v", got)
	}
	if dataroot.ChangedEvent.Name() != "environment.data_root_changed" {
		t.Fatalf("event name drifted: %q", dataroot.ChangedEvent.Name())
	}
}

func TestPublishWithoutSubscribersIsHarmless(t *testing.T) {
	bus := hooks.NewBus()
	defer func() { _ = bus.Close(context.Background()) }() //nolint:errcheck // test teardown
	hooks.Publish(bus, dataroot.ChangedEvent, dataroot.Changed{EnvironmentID: "e"})
}

func TestMissingRequiredProviderIsANamedError(t *testing.T) {
	h := module.NewHost()
	err := h.Add(module.New("consumer", func(r module.Registrar) error {
		module.Require(r, dataroot.Key)
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Plan()
	var missing *module.MissingProviderError
	if !errors.As(err, &missing) {
		t.Fatalf("want *MissingProviderError, got %v", err)
	}
}

func TestOptionalConsumerBootsWithoutProvider(t *testing.T) {
	h := module.NewHost()
	var seen bool
	if err := h.Add(module.New("consumer", func(r module.Registrar) error {
		module.Optional(r, dataroot.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			_, seen = module.Lookup(s, dataroot.Key)
			return nil
		})
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(t.Context()); err != nil {
		t.Fatalf("an optional consumer must boot with no provider: %v", err)
	}
	if seen {
		t.Fatal("no provider was supplied, Lookup must report absence")
	}
}
