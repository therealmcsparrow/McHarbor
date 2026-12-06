// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func TestPublishConnectedCarriesTheHandshake(t *testing.T) {
	bus := hooks.NewBus(hooks.WithWorkers(1))
	t.Cleanup(func() { _ = bus.Close(context.Background()) }) //nolint:errcheck // test teardown
	got := make(chan agentws.Connected, 1)
	if _, err := hooks.Subscribe(bus, agentws.ConnectedEvent, func(_ context.Context, c agentws.Connected) { got <- c }); err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, bus: bus}
	h.publishConnected("env-1", &coreagent.AuthPayload{
		AgentVersion: "2026.12.01", AgentBuild: "202612051800", InstallKind: "native",
		Capabilities: []string{coreagent.CapabilityDataRoot}, DataRootHello: []byte(`{"suggested":"/mnt/user/appdata"}`),
	})
	select {
	case c := <-got:
		if c.EnvID != "env-1" || c.Version != "2026.12.01" || c.Build != "202612051800" || c.InstallKind != "native" ||
			len(c.Capabilities) != 1 || string(c.DataRootHello) != `{"suggested":"/mnt/user/appdata"}` {
			t.Fatalf("event = %+v", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("agent.connected not published")
	}

	// A handler built without a bus publishes nothing and does not panic.
	(&Handler{app: h.app}).publishConnected("env-1", &coreagent.AuthPayload{})
}
