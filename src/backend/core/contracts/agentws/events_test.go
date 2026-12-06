// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agentws_test

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func TestConnectedEventDeliversInOrder(t *testing.T) {
	bus := hooks.NewBus(hooks.WithWorkers(1))
	var got []string
	done := make(chan struct{})
	unsub, err := hooks.Subscribe(bus, agentws.ConnectedEvent, func(_ context.Context, c agentws.Connected) {
		got = append(got, c.EnvID)
		if len(got) == 2 {
			close(done)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer unsub()
	hooks.Publish(bus, agentws.ConnectedEvent, agentws.Connected{EnvID: "e1", Version: "2026.12.01", DataRootHello: []byte(`{"active":""}`)})
	hooks.Publish(bus, agentws.ConnectedEvent, agentws.Connected{EnvID: "e2"})
	<-done
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got[0] != "e1" || got[1] != "e2" {
		t.Fatalf("out of order: %v", got)
	}
	if agentws.ConnectedEvent.Name() != "agent.connected" {
		t.Fatalf("event name drifted: %q", agentws.ConnectedEvent.Name())
	}
}
