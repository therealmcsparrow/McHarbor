// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func newConnector(t *testing.T) (*Connector, *fakeLink) {
	t.Helper()
	_, database := newTestStore(t)
	if _, err := database.Exec(`UPDATE environments SET connection_type = 'agent'`); err != nil {
		t.Fatal(err)
	}
	link := &fakeLink{}
	svc := NewService(database, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.agents = func(string) agentLink { return link }
	c := NewConnector(svc)
	t.Cleanup(c.Stop)
	return c, link
}

func TestConnectedStoresTheSuggestionWithoutApplyingIt(t *testing.T) {
	c, link := newConnector(t)
	hello := []byte(`{"active":"","suggested":"/mnt/user/appdata","platform":"unraid","installKind":"native"}`)
	if err := c.Connected(context.Background(), agentws.Connected{EnvID: "env-1", DataRootHello: hello}); err != nil {
		t.Fatal(err)
	}
	row, err := c.svc.store.Get(context.Background(), "env-1")
	if err != nil || row.SuggestedRoot != "/mnt/user/appdata" || row.SuggestedPlatform != "unraid" || row.DataRoot != "" {
		t.Fatalf("row = %+v, %v", row, err)
	}
	if calls := link.opCalls(); len(calls) != 0 {
		t.Fatalf("a suggestion must not be pushed: %v", calls)
	}
}

func TestConnectedPushesAStoredRootTheAgentLacks(t *testing.T) {
	c, link := newConnector(t)
	ctx := context.Background()
	if _, err := c.svc.store.Put(ctx, "env-1", "/srv/data", 12); err != nil {
		t.Fatal(err)
	}
	if err := c.Connected(ctx, agentws.Connected{EnvID: "env-1", DataRootHello: []byte(`{"active":""}`)}); err != nil {
		t.Fatal(err)
	}
	if calls := link.opCalls(); len(calls) != 1 || calls[0] != OpConfig {
		t.Fatalf("ops = %v, want one config", calls)
	}
	row, err := c.svc.store.Get(ctx, "env-1")
	if err != nil || row.AppliedRoot != "/srv/data" {
		t.Fatalf("applied = %q", row.AppliedRoot)
	}

	// An agent that already applies it is not sent it again.
	if err := c.Connected(ctx, agentws.Connected{EnvID: "env-1", DataRootHello: []byte(`{"active":"/srv/data"}`)}); err != nil {
		t.Fatal(err)
	}
	if calls := link.opCalls(); len(calls) != 1 {
		t.Fatalf("ops = %v, want no second config", calls)
	}
}

func TestConnectedLeavesAnAgentEnvRootAlone(t *testing.T) {
	c, link := newConnector(t)
	if err := c.Connected(context.Background(), agentws.Connected{EnvID: "env-1", DataRootHello: []byte(`{"active":"/data","suggested":"/data","platform":"agent-env"}`)}); err != nil {
		t.Fatal(err)
	}
	if calls := link.opCalls(); len(calls) != 0 {
		t.Fatalf("an unset host root must not clear the agent's own fallback: %v", calls)
	}
}

func TestConnectorFollowsTheBus(t *testing.T) {
	c, link := newConnector(t)
	if _, err := c.svc.store.Put(context.Background(), "env-1", "/srv/data", 24); err != nil {
		t.Fatal(err)
	}
	bus := hooks.NewBus(hooks.WithWorkers(1))
	t.Cleanup(func() { _ = bus.Close(context.Background()) }) //nolint:errcheck // test teardown
	if err := c.Subscribe(bus); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, agentws.ConnectedEvent, agentws.Connected{EnvID: "env-1"})
	deadline := time.Now().Add(5 * time.Second)
	for len(link.opCalls()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if calls := link.opCalls(); len(calls) != 1 || calls[0] != OpConfig {
		t.Fatalf("ops = %v, want config pushed from the event", calls)
	}
}

// TestConnectedDropsAnOutOfBoundsHello: the hello is agent-controlled text shown in the UI, so
// a suggestion that is not a bounded, printable absolute path and a platform that is not a
// short printable token are stored as empty rather than as sent.
func TestConnectedDropsAnOutOfBoundsHello(t *testing.T) {
	cases := []struct {
		name, suggested, platform, wantSuggested, wantPlatform string
	}{
		{"valid", "/mnt/user/appdata", "unraid", "/mnt/user/appdata", "unraid"},
		{"relative suggestion", "mnt/user", "unraid", "", "unraid"},
		{"dotted suggestion", "/mnt/../etc", "unraid", "", "unraid"},
		{"long suggestion", "/" + strings.Repeat("a", 600), "unraid", "", "unraid"},
		{"control in suggestion", "/mnt/a\u0007b", "unraid", "", "unraid"},
		{"non-printable in suggestion", "/mnt/a" + string(rune(0x200b)) + "b", "unraid", "", "unraid"},
		{"long platform", "/srv/data", strings.Repeat("p", 33), "/srv/data", ""},
		{"control in platform", "/srv/data", "unr\naid", "/srv/data", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newConnector(t)
			hello, err := json.Marshal(Hello{Suggested: tc.suggested, Platform: tc.platform, InstallKind: "native"})
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Connected(context.Background(), agentws.Connected{EnvID: "env-1", DataRootHello: hello}); err != nil {
				t.Fatal(err)
			}
			row, err := c.svc.store.Get(context.Background(), "env-1")
			if err != nil || row.SuggestedRoot != tc.wantSuggested || row.SuggestedPlatform != tc.wantPlatform {
				t.Fatalf("row = %+v, %v; want suggested %q platform %q", row, err, tc.wantSuggested, tc.wantPlatform)
			}
		})
	}
}
