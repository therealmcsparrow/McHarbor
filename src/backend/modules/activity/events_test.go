// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package activity

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/events"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// TestCollectorPublishesContainerAndImageEvents checks the two events that replaced the
// collector's listener setters carry the same filtering: create/rename/start containers
// with a name and an id, image pulls only, and nothing at all without a bus.
func TestCollectorPublishesContainerAndImageEvents(t *testing.T) {
	bus := hooks.NewBus()
	var states []containersc.StateChanged
	var pulls []containersc.ImagePulled
	if _, err := hooks.Subscribe(bus, containersc.StateChangedEvent, func(_ context.Context, ev containersc.StateChanged) { states = append(states, ev) }); err != nil {
		t.Fatal(err)
	}
	if _, err := hooks.Subscribe(bus, containersc.ImagePulledEvent, func(_ context.Context, ev containersc.ImagePulled) { pulls = append(pulls, ev) }); err != nil {
		t.Fatal(err)
	}
	c := NewCollector(nil, nil, nil, WithBus(bus))
	env := "env-1"
	ctx := context.Background()
	named := events.Actor{ID: "c1", Attributes: map[string]string{"name": "/web"}}
	c.notifyContainerListener(ctx, &env, events.Message{Type: events.ContainerEventType, Action: events.ActionCreate, Actor: named})
	c.notifyContainerListener(ctx, &env, events.Message{Type: events.ContainerEventType, Action: events.ActionStop, Actor: named})
	c.notifyContainerListener(ctx, &env, events.Message{Type: events.ContainerEventType, Action: events.ActionStart, Actor: events.Actor{ID: "c2"}})
	c.notifyImageListener(ctx, &env, events.Message{Type: events.ImageEventType, Action: events.ActionPull, Actor: events.Actor{ID: "nginx:1.27"}})
	c.notifyImageListener(ctx, &env, events.Message{Type: events.ImageEventType, Action: events.ActionDelete, Actor: events.Actor{ID: "nginx:1.27"}})
	if err := bus.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0] != (containersc.StateChanged{EnvironmentID: "env-1", ContainerID: "c1", Name: "web", Action: "create"}) {
		t.Fatalf("container.state_changed = %+v, want one create for web", states)
	}
	if len(pulls) != 1 || pulls[0].Ref != "nginx:1.27" || pulls[0].EnvironmentID != "env-1" {
		t.Fatalf("image.pulled = %+v, want one pull", pulls)
	}

	bare := NewCollector(nil, nil, nil)
	bare.notifyContainerListener(ctx, &env, events.Message{Type: events.ContainerEventType, Action: events.ActionCreate, Actor: named})
}

// TestCollectorPublishesStatusChanges: availability history follows the actions that change
// whether a container serves, health included, with the compose project and the event time,
// and never an exec, a create or an event with no environment.
func TestCollectorPublishesStatusChanges(t *testing.T) {
	bus := hooks.NewBus()
	var (
		mu  sync.Mutex
		got []containersc.StatusChanged
	)
	if _, err := hooks.Subscribe(bus, containersc.StatusChangedEvent, func(_ context.Context, ev containersc.StatusChanged) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, ev)
	}); err != nil {
		t.Fatal(err)
	}
	c := NewCollector(nil, nil, nil, WithBus(bus))
	env := "env-1"
	ctx := context.Background()
	actor := events.Actor{ID: "c1", Attributes: map[string]string{"name": "web", "com.docker.compose.project": "shop"}}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	msg := func(action events.Action) events.Message {
		return events.Message{Type: events.ContainerEventType, Action: action, Actor: actor, TimeNano: at.UnixNano()}
	}
	c.notifyStatusListener(ctx, &env, msg(events.ActionDie))
	c.notifyStatusListener(ctx, &env, msg(events.ActionHealthStatusUnhealthy))
	c.notifyStatusListener(ctx, &env, msg(events.ActionCreate))
	c.notifyStatusListener(ctx, &env, msg("exec_start: sh"))
	c.notifyStatusListener(ctx, nil, msg(events.ActionStart))
	if err := bus.Close(ctx); err != nil {
		t.Fatal(err)
	}
	want := containersc.StatusChanged{EnvironmentID: "env-1", ContainerID: "c1", Name: "web", Project: "shop", Action: "die", At: at}
	mu.Lock()
	defer mu.Unlock()
	sort.Slice(got, func(i, j int) bool { return got[i].Action < got[j].Action })
	if len(got) != 2 || got[0] != want || got[1].Action != string(events.ActionHealthStatusUnhealthy) {
		t.Fatalf("container.status_changed = %+v, want die and unhealthy", got)
	}
}
