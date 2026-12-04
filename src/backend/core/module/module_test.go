// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// testMod is a module whose declarations and callbacks are set per test.
type testMod struct {
	name     string
	register func(r module.Registrar)
}

func (m testMod) Name() string { return m.name }

func (m testMod) Register(r module.Registrar) error {
	if m.register != nil {
		m.register(r)
	}
	return nil
}

// recorder logs lifecycle calls in the order they happen, from any goroutine.
type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, s)
}

func (r *recorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

var (
	keyDB    = module.NewKey[string]("test.db")
	keyCache = module.NewKey[int]("test.cache")
	keyAudit = module.NewKey[bool]("test.audit")
)

func newHost(t *testing.T, mods ...module.Module) *module.Host {
	t.Helper()
	h := module.NewHost(module.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err := h.Add(mods...); err != nil {
		t.Fatal(err)
	}
	return h
}

// TestResolverOrdersProvidersBeforeConsumers guards the topological order and
// that independent modules keep the order they were added in.
func TestResolverOrdersProvidersBeforeConsumers(t *testing.T) {
	h := newHost(t,
		testMod{name: "api", register: func(r module.Registrar) {
			module.Require(r, keyDB)
			module.Require(r, keyCache)
		}},
		testMod{name: "standalone"},
		testMod{name: "cache", register: func(r module.Registrar) {
			module.Provide(r, keyCache)
			module.Require(r, keyDB)
		}},
		testMod{name: "db", register: func(r module.Registrar) { module.Provide(r, keyDB) }},
		testMod{name: "later"},
	)
	got, err := h.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"standalone", "db", "cache", "api", "later"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

// TestResolverKeepsAddOrderWithoutDependencies is the shadow-mode property:
// Legacy and Declared modules declare nothing, so main.go's order survives.
func TestResolverKeepsAddOrderWithoutDependencies(t *testing.T) {
	names := []string{"auth", "health", "containers", "images", "openapi"}
	h := module.NewHost()
	for _, n := range names {
		if err := h.Add(module.Declared(n)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := h.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if d := module.DiffOrder(names, got); len(d) != 0 {
		t.Fatalf("diff = %v", d)
	}
}

// TestOptionalOrdersAfterAProviderAndToleratesNone guards Optional: it orders
// like Require when a provider exists and is skipped when none does.
func TestOptionalOrdersAfterAProviderAndToleratesNone(t *testing.T) {
	user := testMod{name: "user", register: func(r module.Registrar) {
		module.Optional(r, keyAudit)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			if _, ok := module.Lookup(s, keyAudit); ok {
				return errors.New("lookup found a value nobody set")
			}
			return nil
		})
	}}
	if err := newHost(t, user).Boot(t.Context()); err != nil {
		t.Fatalf("boot without provider: %v", err)
	}

	user.register = func(r module.Registrar) { module.Optional(r, keyAudit) }
	audit := testMod{name: "audit", register: func(r module.Registrar) {
		module.Provide(r, keyAudit)
		r.OnMount(func(_ context.Context, s *module.Scope) error { return module.Set(s, keyAudit, true) })
	}}
	got, err := newHost(t, user, audit).Plan()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"audit", "user"}) {
		t.Fatalf("order = %v, want [audit user]", got)
	}
}

// TestAbsenceIsValid guards that an empty host plans, boots and stops cleanly.
func TestAbsenceIsValid(t *testing.T) {
	h := module.NewHost()
	if err := h.Add(nil); err != nil {
		t.Fatalf("Add(nil) = %v", err)
	}
	got, err := h.Plan()
	if err != nil || len(got) != 0 {
		t.Fatalf("plan = %v, %v; want empty, nil", got, err)
	}
	if err := h.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := h.Add(module.Declared("late")); !errors.Is(err, module.ErrBooted) {
		t.Fatalf("Add after plan = %v, want ErrBooted", err)
	}
}

// TestMissingProviderIsANamedError guards that a required key nobody provides
// fails the boot with both sides named, before anything mounts.
func TestMissingProviderIsANamedError(t *testing.T) {
	mounted := false
	h := newHost(t,
		testMod{name: "first", register: func(r module.Registrar) {
			r.OnMount(func(context.Context, *module.Scope) error { mounted = true; return nil })
		}},
		testMod{name: "api", register: func(r module.Registrar) { module.Require(r, keyDB) }},
	)
	err := h.Boot(t.Context())
	var mp *module.MissingProviderError
	if !errors.As(err, &mp) || mp.Module != "api" || mp.Key != "test.db" {
		t.Fatalf("err = %v, want MissingProviderError{api, test.db}", err)
	}
	if !strings.Contains(err.Error(), "api") || !strings.Contains(err.Error(), "test.db") {
		t.Fatalf("message %q does not name both sides", err)
	}
	if mounted {
		t.Fatal("a module mounted before the plan failed")
	}
}

// TestSupplyCountsAsAProvider guards host-supplied values and a Get through them.
func TestSupplyCountsAsAProvider(t *testing.T) {
	var got string
	h := newHost(t, testMod{name: "api", register: func(r module.Registrar) {
		module.Require(r, keyDB)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			v, err := module.Get(s, keyDB)
			got = v
			return err
		})
	}})
	if err := module.Supply(h, keyDB, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got != "sqlite" {
		t.Fatalf("got %q, want sqlite", got)
	}
}

// TestCycleIsANamedError guards cycle detection and that the message lists the loop.
func TestCycleIsANamedError(t *testing.T) {
	h := newHost(t,
		testMod{name: "free"},
		testMod{name: "a", register: func(r module.Registrar) {
			module.Provide(r, keyDB)
			module.Require(r, keyAudit)
		}},
		testMod{name: "b", register: func(r module.Registrar) {
			module.Provide(r, keyCache)
			module.Require(r, keyDB)
		}},
		testMod{name: "c", register: func(r module.Registrar) {
			module.Provide(r, keyAudit)
			module.Require(r, keyCache)
		}},
	)
	_, err := h.Plan()
	var ce *module.CycleError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want CycleError", err)
	}
	if len(ce.Path) != 4 || ce.Path[0] != ce.Path[3] {
		t.Fatalf("path = %v, want a closed loop of a, b, c", ce.Path)
	}
	members := slices.Sorted(slices.Values(ce.Path[:3]))
	if !slices.Equal(members, []string{"a", "b", "c"}) {
		t.Fatalf("cycle members = %v, want a, b, c (and never free)", members)
	}
}

// TestDuplicatesAreRefused guards duplicate module names and duplicate providers.
func TestDuplicatesAreRefused(t *testing.T) {
	var de *module.DuplicateError
	h := module.NewHost()
	if err := h.Add(module.Declared("x"), module.Declared("x")); !errors.As(err, &de) {
		t.Fatalf("duplicate name: err = %v", err)
	}
	prov := func(n string) module.Module {
		return testMod{name: n, register: func(r module.Registrar) { module.Provide(r, keyDB) }}
	}
	if _, err := newHost(t, prov("p1"), prov("p2")).Plan(); !errors.As(err, &de) || de.First != "p1" || de.Then != "p2" {
		t.Fatalf("duplicate provider: err = %v", err)
	}
}

// TestProviderThatNeverSetsItsValueFailsBoot guards that a declared Provide
// is a promise: mounting without Set is a named error, not a nil downstream.
func TestProviderThatNeverSetsItsValueFailsBoot(t *testing.T) {
	h := newHost(t, testMod{name: "db", register: func(r module.Registrar) { module.Provide(r, keyDB) }})
	var mv *module.MissingValueError
	if err := h.Boot(t.Context()); !errors.As(err, &mv) || mv.Module != "db" {
		t.Fatalf("err = %v, want MissingValueError for db", err)
	}
}

// TestUndeclaredAccessIsRefused guards Set and Get against keys a module never declared.
func TestUndeclaredAccessIsRefused(t *testing.T) {
	h := newHost(t, testMod{name: "sneaky", register: func(r module.Registrar) {
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			if err := module.Set(s, keyDB, "x"); !errors.Is(err, module.ErrUndeclared) {
				return errors.New("set of an undeclared key was accepted")
			}
			if _, err := module.Get(s, keyCache); !errors.Is(err, module.ErrUndeclared) {
				return errors.New("get of an undeclared key was accepted")
			}
			return nil
		})
	}})
	if err := h.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func lifecycleMod(rec *recorder, name string, failStart bool, deps func(module.Registrar)) module.Module {
	return testMod{name: name, register: func(r module.Registrar) {
		if deps != nil {
			deps(r)
		}
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			rec.add("mount " + name)
			if name == "db" {
				return module.Set(s, keyDB, "ok")
			}
			return nil
		})
		r.OnStart(func(context.Context) error {
			rec.add("start " + name)
			if failStart {
				return errors.New("start failed")
			}
			return nil
		})
		r.OnStop(func(context.Context) error { rec.add("stop " + name); return nil })
	}}
}

// TestLifecycleStartsInOrderAndStopsInReverse guards the runner: every mount
// precedes every start, starts follow the resolved order, stops reverse it.
func TestLifecycleStartsInOrderAndStopsInReverse(t *testing.T) {
	rec := &recorder{}
	h := newHost(t,
		lifecycleMod(rec, "api", false, func(r module.Registrar) { module.Require(r, keyDB) }),
		lifecycleMod(rec, "db", false, func(r module.Registrar) { module.Provide(r, keyDB) }),
	)
	if err := h.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{"mount db", "mount api", "start db", "start api", "stop api", "stop db"}
	if got := rec.list(); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if err := h.Stop(t.Context()); err != nil || len(rec.list()) != len(want) {
		t.Fatal("second Stop stopped something again")
	}
	if err := h.Boot(t.Context()); !errors.Is(err, module.ErrBooted) {
		t.Fatalf("second Boot = %v, want ErrBooted", err)
	}
}

// TestFailedStartStopsWhatStarted guards rollback: a failing start stops the
// modules already started, in reverse, and never starts the rest.
func TestFailedStartStopsWhatStarted(t *testing.T) {
	rec := &recorder{}
	h := newHost(t,
		lifecycleMod(rec, "one", false, nil),
		lifecycleMod(rec, "two", true, nil),
		lifecycleMod(rec, "three", false, nil),
	)
	if err := h.Boot(t.Context()); err == nil || !strings.Contains(err.Error(), "module two: start") {
		t.Fatalf("err = %v, want module two start failure", err)
	}
	want := []string{"mount one", "mount two", "mount three", "start one", "start two", "stop one"}
	if got := rec.list(); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

// TestBootHonoursACancelledContext guards that a cancelled boot mounts nothing.
func TestBootHonoursACancelledContext(t *testing.T) {
	rec := &recorder{}
	h := newHost(t, lifecycleMod(rec, "one", false, nil))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := h.Boot(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(rec.list()) != 0 {
		t.Fatalf("calls = %v, want none", rec.list())
	}
}

// TestLegacyMountsWithTheSuppliedDeps guards the adapter every existing module enters through.
func TestLegacyMountsWithTheSuppliedDeps(t *testing.T) {
	type appDeps struct{ name string }
	depsKey := module.NewKey[*appDeps]("test.app")
	var order []string
	mount := func(n string) func(*appDeps) {
		return func(d *appDeps) { order = append(order, n+"@"+d.name) }
	}
	h := newHost(t, module.Legacy("containers", depsKey, mount("containers")), module.Legacy("images", depsKey, mount("images")))
	if err := module.Supply(h, depsKey, &appDeps{name: "app"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"containers@app", "images@app"}) {
		t.Fatalf("mounted %v", order)
	}

	var mp *module.MissingProviderError
	if err := newHost(t, module.Legacy("orphan", depsKey, mount("orphan"))).Boot(t.Context()); !errors.As(err, &mp) {
		t.Fatalf("legacy without supplied deps: err = %v, want MissingProviderError", err)
	}
	if err := newHost(t, module.Legacy[*appDeps]("nil", depsKey, nil)).Boot(t.Context()); !errors.Is(err, module.ErrNoMount) {
		t.Fatalf("legacy with nil mount: err = %v, want ErrNoMount", err)
	}
}

// TestRegistrarExposesTheHostBus guards that modules reach the hook bus through Register.
func TestRegistrarExposesTheHostBus(t *testing.T) {
	bus := hooks.NewBus()
	t.Cleanup(func() {
		if err := bus.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	var seen *hooks.Bus
	h := module.NewHost(module.WithBus(bus))
	if err := h.Add(testMod{name: "m", register: func(r module.Registrar) { seen = r.Hooks() }}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Plan(); err != nil {
		t.Fatal(err)
	}
	if seen != bus {
		t.Fatal("Registrar.Hooks did not return the host bus")
	}
}

// TestDiffOrder guards the shadow-mode report itself.
func TestDiffOrder(t *testing.T) {
	if d := module.DiffOrder([]string{"a", "b"}, []string{"a", "b"}); len(d) != 0 {
		t.Fatalf("equal orders diffed: %v", d)
	}
	d := module.DiffOrder([]string{"a", "b", "c"}, []string{"b", "a", "x"})
	joined := strings.Join(d, "\n")
	for _, want := range []string{"missing from resolver order: c", "not in reference order: x", "position 0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("diff %q lacks %q", joined, want)
		}
	}
}

// TestConcurrentStop exists for the race detector: Stop may race a signal handler.
func TestConcurrentStop(t *testing.T) {
	rec := &recorder{}
	h := newHost(t, lifecycleMod(rec, "one", false, nil), lifecycleMod(rec, "two", false, nil))
	if err := h.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := h.Stop(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	stops := 0
	for _, c := range rec.list() {
		if strings.HasPrefix(c, "stop ") {
			stops++
		}
	}
	if stops != 2 {
		t.Fatalf("stops = %d, want 2", stops)
	}
}
