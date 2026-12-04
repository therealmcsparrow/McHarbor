// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginhooks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/alertnotice"
	"github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

func closeBus(t *testing.T, bus *hooks.Bus) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := bus.Close(ctx); err != nil {
		t.Error(err)
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newHub(t *testing.T) (*Hub, *hooks.Bus) {
	t.Helper()
	bus := hooks.NewBus(hooks.WithLogger(quiet()))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := bus.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	return NewHub(bus, quiet(), WithQueueSize(2)), bus
}

type sink struct {
	mu  sync.Mutex
	got []string
	ch  chan struct{}
}

func newSink() *sink { return &sink{ch: make(chan struct{}, 64)} }

func (s *sink) handle(payload []byte) {
	s.mu.Lock()
	s.got = append(s.got, string(payload))
	s.mu.Unlock()
	s.ch <- struct{}{}
}

func (s *sink) wait(t *testing.T) {
	t.Helper()
	select {
	case <-s.ch:
	case <-time.After(5 * time.Second):
		t.Fatal("no event reached the plugin")
	}
}

// TestEventNamesAgreeWithTheManifestList holds plugincaps.HookEvents to the events the hub
// can bind, so a name the manifest accepts always has a payload, and the reverse.
func TestEventNamesAgreeWithTheManifestList(t *testing.T) {
	got := Events()
	want := slices.Clone(plugincaps.HookEvents)
	sort.Strings(got)
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Fatalf("hub events %v differ from plugincaps.HookEvents %v", got, want)
	}
}

// TestAbsentHubIsNilSafe is the absence case: no bus, no hub, no subscription, no panic.
func TestAbsentHubIsNilSafe(t *testing.T) {
	var h *Hub
	err := h.Attach("addon-x", []string{"image.pulled"}, func(func(string, func([]byte)) error) error { return nil })
	if err != nil {
		t.Fatalf("a nil hub must accept and ignore an attach, got %v", err)
	}
	h.Detach("addon-x")
	if h.Dropped("addon-x") != 0 {
		t.Fatal("a nil hub drops nothing")
	}
	h = NewHub(nil, quiet())
	if err := h.Attach("addon-x", []string{"image.pulled"}, func(func(string, func([]byte)) error) error { return nil }); err != nil {
		t.Fatalf("a hub with no bus must accept and ignore an attach, got %v", err)
	}
}

// TestEventArrivesAsBuiltinPayload covers delivery: the plugin gets plain JSON built from
// builtin types, never a core type.
func TestEventArrivesAsBuiltinPayload(t *testing.T) {
	h, bus := newHub(t)
	s := newSink()
	err := h.Attach("addon-x", []string{"environment.deleted", "container.state_changed"}, func(sub func(string, func([]byte)) error) error {
		if err := sub("environment.deleted", s.handle); err != nil {
			return err
		}
		return sub("container.state_changed", s.handle)
	})
	if err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, environments.DeletedEvent, environments.Deleted{ID: "env-1"})
	s.wait(t)
	hooks.Publish(bus, containers.StateChangedEvent, containers.StateChanged{EnvironmentID: "env-2", ContainerID: "c1", Name: "web", Action: "start"})
	s.wait(t)

	s.mu.Lock()
	defer s.mu.Unlock()
	var a, b map[string]any
	if err := json.Unmarshal([]byte(s.got[0]), &a); err != nil || a["id"] != "env-1" {
		t.Fatalf("environment.deleted payload = %s, %v", s.got[0], err)
	}
	if err := json.Unmarshal([]byte(s.got[1]), &b); err != nil || b["environmentId"] != "env-2" || b["name"] != "web" || b["action"] != "start" {
		t.Fatalf("container.state_changed payload = %s, %v", s.got[1], err)
	}
}

// TestUndeclaredOrUnknownEventIsRefused keeps a plugin to what its manifest named.
func TestUndeclaredOrUnknownEventIsRefused(t *testing.T) {
	h, bus := newHub(t)
	s := newSink()
	var undeclared, unknown error
	err := h.Attach("addon-x", []string{"environment.deleted"}, func(sub func(string, func([]byte)) error) error {
		undeclared = sub("image.pulled", s.handle)
		unknown = sub("container.exploded", s.handle)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(undeclared, ErrNotDeclared) || !errors.Is(unknown, ErrNotDeclared) {
		t.Fatalf("undeclared = %v, unknown = %v, want ErrNotDeclared for both", undeclared, unknown)
	}
	hooks.Publish(bus, alertnotice.Event, alertnotice.Notice{AlertID: "a"})
	select {
	case <-s.ch:
		t.Fatal("a refused subscription received an event")
	case <-time.After(100 * time.Millisecond):
	}
}

// TestSlowPluginDoesNotBlockTheBus is the bound: a handler that never returns costs its own
// queue and counted drops, and the bus keeps accepting and delivering to others.
func TestSlowPluginDoesNotBlockTheBus(t *testing.T) {
	h, bus := newHub(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	entered := make(chan struct{}, 1)
	err := h.Attach("addon-slow", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
		return sub("image.pulled", func([]byte) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	fast := newSink()
	if _, err := hooks.Subscribe(bus, containers.ImagePulledEvent, func(_ context.Context, v containers.ImagePulled) { fast.handle([]byte(v.Ref)) }); err != nil {
		t.Fatal(err)
	}

	for i := range 20 {
		if !hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{EnvironmentID: "e", Ref: "r", Action: "pull"}) {
			t.Fatalf("publish %d was refused: the slow plugin must not fill the bus", i)
		}
	}
	for range 20 {
		fast.wait(t)
	}
	<-entered
	if h.Dropped("addon-slow") == 0 {
		t.Fatal("a plugin that cannot keep up must have its drops counted")
	}
}

// TestPanickingHandlerIsRecovered keeps one broken plugin from ending its own delivery.
func TestPanickingHandlerIsRecovered(t *testing.T) {
	h, bus := newHub(t)
	s := newSink()
	calls := 0
	err := h.Attach("addon-x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
		return sub("image.pulled", func(p []byte) {
			calls++
			if calls == 1 {
				panic("boom")
			}
			s.handle(p)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "one"})
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "two"})
	s.wait(t)
	if h.Panics("addon-x") != 1 {
		t.Fatalf("panics = %d, want 1 recovered", h.Panics("addon-x"))
	}
}

// TestDetachUnsubscribes covers unload: no event reaches the plugin afterwards and the bus
// holds no subscriber for it.
func TestDetachUnsubscribes(t *testing.T) {
	h, bus := newHub(t)
	s := newSink()
	if err := h.Attach("addon-x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
		return sub("image.pulled", s.handle)
	}); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "before"})
	s.wait(t)
	h.Detach("addon-x")
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "after"})
	select {
	case <-s.ch:
		t.Fatal("an unloaded plugin received an event")
	case <-time.After(150 * time.Millisecond):
	}
	if h.Attached("addon-x") {
		t.Fatal("the hub still lists a detached plugin")
	}
}

// TestReattachReplacesThePreviousSubscription covers a plugin reload.
func TestReattachReplacesThePreviousSubscription(t *testing.T) {
	h, bus := newHub(t)
	first, second := newSink(), newSink()
	attach := func(s *sink) {
		if err := h.Attach("addon-x", []string{"image.pulled"}, func(sub func(string, func([]byte)) error) error {
			return sub("image.pulled", s.handle)
		}); err != nil {
			t.Fatal(err)
		}
	}
	attach(first)
	attach(second)
	hooks.Publish(bus, containers.ImagePulledEvent, containers.ImagePulled{Ref: "x"})
	second.wait(t)
	select {
	case <-first.ch:
		t.Fatal("the replaced subscription still received an event")
	case <-time.After(100 * time.Millisecond):
	}
}
