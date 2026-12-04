// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginhooks

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func publishPulls(bus *hooks.Bus, n int) {
	for range n {
		hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "r"})
	}
}

// TestDetachWaitsForTheInFlightHandlerAndNothingStartsAfterIt guards the unload contract: when
// Detach returns the handler that was running has finished and no queued event starts one. The
// worker used to pick randomly between stop and a queued event, so it is repeated.
func TestDetachWaitsForTheInFlightHandlerAndNothingStartsAfterIt(t *testing.T) {
	for i := range 30 {
		bus := hooks.NewBus(hooks.WithLogger(quiet()))
		h := NewHub(bus, quiet(), WithQueueSize(64))
		release := make(chan struct{})
		entered := make(chan struct{}, 1)
		var detached, finished atomic.Bool
		var after atomic.Int32
		var first atomic.Bool
		if err := h.Attach("x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
			return sub("image.pulled", func([]byte) {
				if detached.Load() {
					after.Add(1)
				}
				if first.CompareAndSwap(false, true) {
					entered <- struct{}{}
					<-release
					finished.Store(true)
				}
			})
		}); err != nil {
			t.Fatal(err)
		}
		publishPulls(bus, 40)
		<-entered
		returned := make(chan struct{})
		go func() {
			h.Detach("x")
			detached.Store(true)
			close(returned)
		}()
		select {
		case <-returned:
			t.Fatalf("round %d: Detach returned while a handler was still running", i)
		case <-time.After(20 * time.Millisecond):
		}
		close(release)
		<-returned
		if !finished.Load() {
			t.Fatalf("round %d: Detach returned before the in-flight handler finished", i)
		}
		time.Sleep(20 * time.Millisecond)
		if n := after.Load(); n != 0 {
			t.Fatalf("round %d: %d handler call(s) started after Detach returned", i, n)
		}
		closeBus(t, bus)
	}
}

// TestDetachOfAStuckPluginIsBounded keeps a handler that never returns from hanging unload.
func TestDetachOfAStuckPluginIsBounded(t *testing.T) {
	bus := hooks.NewBus(hooks.WithLogger(quiet()))
	defer closeBus(t, bus)
	h := NewHub(bus, quiet(), WithDetachTimeout(50*time.Millisecond))
	stuck := make(chan struct{})
	defer close(stuck)
	entered := make(chan struct{}, 1)
	var calls atomic.Int32
	if err := h.Attach("x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
		return sub("image.pulled", func([]byte) {
			if calls.Add(1) == 1 {
				entered <- struct{}{}
				<-stuck
			}
		})
	}); err != nil {
		t.Fatal(err)
	}
	publishPulls(bus, 5)
	<-entered
	done := make(chan struct{})
	go func() { h.Detach("x"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Detach hung on a stuck handler")
	}
	if h.Attached("x") {
		t.Fatal("a detached plugin is still listed")
	}
}

// TestPanicInRegisterIsContainedAndTornDown covers a plugin bug in SubscribeHooks: it neither
// escapes nor leaves a subscription behind.
func TestPanicInRegisterIsContainedAndTornDown(t *testing.T) {
	h, bus := newHub(t)
	s := newSink()
	err := h.Attach("x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
		if err := sub("image.pulled", s.handle); err != nil {
			return err
		}
		panic("plugin bug")
	})
	if err == nil {
		t.Fatal("a panicking register must be reported as an error")
	}
	if h.RegisterPanics() != 1 {
		t.Fatalf("register panics = %d, want 1", h.RegisterPanics())
	}
	if h.Attached("x") || h.BusSubscriptions() != 0 {
		t.Fatalf("attached=%v bus subscriptions=%d, want none", h.Attached("x"), h.BusSubscriptions())
	}
	publishPulls(bus, 1)
	select {
	case <-s.ch:
		t.Fatal("a subscription made before the panic still delivers")
	case <-time.After(100 * time.Millisecond):
	}
}

// TestSubscribeIsInertOnceRegisterReturnsOrTheHubDetaches stops a plugin that kept the
// subscribe function from creating a bus subscription nothing would ever remove.
func TestSubscribeIsInertOnceRegisterReturnsOrTheHubDetaches(t *testing.T) {
	h, _ := newHub(t)
	var keep func(string, func([]byte)) error
	if err := h.Attach("x", []string{"image.pulled", "environment.deleted"}, func(sub func(string, func([]byte)) error) error {
		keep = sub
		return sub("environment.deleted", func([]byte) {})
	}); err != nil {
		t.Fatal(err)
	}
	if err := keep("image.pulled", func([]byte) {}); err == nil {
		t.Fatal("subscribe after register returned was accepted")
	}
	h.Detach("x")
	if err := keep("image.pulled", func([]byte) {}); err == nil {
		t.Fatal("subscribe after Detach was accepted")
	}
	if n := h.BusSubscriptions(); n != 0 {
		t.Fatalf("%d bus subscription(s) left after Detach", n)
	}
}

// TestDetachRemovesEveryBusSubscription is the leak guard: the bus must hold nothing for the
// plugin once it detaches, whether or not the queue would have swallowed the events anyway.
func TestDetachRemovesEveryBusSubscription(t *testing.T) {
	h, _ := newHub(t)
	if err := h.Attach("x", []string{"image.pulled", "environment.deleted"}, func(sub func(string, func([]byte)) error) error {
		if err := sub("image.pulled", func([]byte) {}); err != nil {
			return err
		}
		return sub("environment.deleted", func([]byte) {})
	}); err != nil {
		t.Fatal(err)
	}
	if n := h.BusSubscriptions(); n != 2 {
		t.Fatalf("bus subscriptions = %d, want 2", n)
	}
	h.Detach("x")
	if n := h.BusSubscriptions(); n != 0 {
		t.Fatalf("bus subscriptions after Detach = %d, want 0", n)
	}
}

// TestSubscribeRacingDetachLeavesNothing runs a late subscribe against Detach; under -race it
// also proves the two are ordered.
func TestSubscribeRacingDetachLeavesNothing(t *testing.T) {
	for range 50 {
		h, _ := newHub(t)
		var keep func(string, func([]byte)) error
		if err := h.Attach("x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
			keep = sub
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := keep("image.pulled", func([]byte) {}); err != nil && !errors.Is(err, ErrClosed) {
				t.Error(err)
			}
		}()
		go func() { defer wg.Done(); h.Detach("x") }()
		wg.Wait()
		if n := h.BusSubscriptions(); n != 0 {
			t.Fatalf("%d bus subscription(s) leaked by a subscribe racing Detach", n)
		}
	}
}
