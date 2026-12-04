// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/agent"
	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
)

type noLocalAgents struct{}

func (noLocalAgents) Transport(string) *agent.AgentTransport { return nil }
func (noLocalAgents) List() []agent.AgentConnection          { return nil }

// clusterNode is one McHarbor node of an in-process cluster: its status-page service over
// the shared database, its hook bus, its bridge and its node-to-node endpoint.
type clusterNode struct {
	id   string
	svc  *Service
	link *nodelink.Link
	srv  *httptest.Server
}

func newClusterNode(t *testing.T, database *sql.DB, id string) *clusterNode {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	n := &clusterNode{id: id, svc: NewService(NewStore(database), nil, nil, defaultAccess()), srv: httptest.NewServer(nil)}
	t.Cleanup(n.srv.Close)
	n.link = nodelink.New(nodelink.NewOwners(database, id, n.srv.URL), nodelink.NewSigner("shared-secret"), noLocalAgents{}, logger)
	n.link.SetRequireTLS(false) // an httptest peer is plain http; production requires TLS
	n.srv.Config.Handler = http.HandlerFunc(n.link.ServeClusterEvent)

	bus := hooks.NewBus(hooks.WithLogger(logger))
	bridge, err := hooks.NewBridge(bus, id, n.link, hooks.WithBridgeLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := bridge.Close(context.Background()); err != nil {
			t.Errorf("close bridge: %v", err)
		}
		if err := bus.Close(context.Background()); err != nil {
			t.Errorf("close bus: %v", err)
		}
	})
	if err := hooks.ShareEvent(bridge, spc.CacheInvalidatedEvent); err != nil {
		t.Fatal(err)
	}
	n.link.SetClusterEventReceiver(bridge)
	if err := n.svc.SubscribeClusterInvalidation(bus); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestHostnameChangeReachesTheOtherNodeAtOnce is CORE-5: a hostname bound on one node is
// answered by the other node straight away, not after its 15 s table reuse runs out. The
// second node's clock is frozen, so without the cluster event it would never re-read.
func TestHostnameChangeReachesTheOtherNodeAtOnce(t *testing.T) {
	_, database := newTestService(t)
	nodeA := newClusterNode(t, database, "node-a")
	nodeB := newClusterNode(t, database, "node-b")
	peers := func(context.Context) ([]nodelink.Peer, error) {
		return []nodelink.Peer{{NodeID: "node-a", AdvertiseURL: nodeA.srv.URL}, {NodeID: "node-b", AdvertiseURL: nodeB.srv.URL}}, nil
	}
	nodeA.link.SetPeers(peers)
	nodeB.link.SetPeers(peers)
	frozen := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	nodeB.svc.now = func() time.Time { return frozen }
	nodeA.svc.SetHostnameProvider(&fakeProvider{available: true}, nil)

	ctx := context.Background()
	page := mustCreate(t, nodeA.svc, "public", true)
	if _, ok := nodeB.svc.bindingFor(ctx, "status.example.com"); ok {
		t.Fatal("no hostname is bound yet")
	}

	if _, err := nodeA.svc.SetHostname(ctx, page.ID, "status.example.com"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		_, ok := nodeB.svc.bindingFor(ctx, "status.example.com")
		return ok
	}, "node-b to serve the new hostname")

	if _, err := nodeA.svc.ClearHostname(ctx, page.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		_, ok := nodeB.svc.bindingFor(ctx, "status.example.com")
		return !ok
	}, "node-b to stop serving the cleared hostname")
}

// TestForgetWithoutABusIsLocalOnly: a single node with no bus forgets synchronously, as before.
func TestForgetWithoutABusIsLocalOnly(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.SubscribeClusterInvalidation(nil); err != nil {
		t.Fatalf("a missing bus is a valid single-node setup: %v", err)
	}
	svc.mu.Lock()
	svc.hostTable = map[string]HostBinding{"x.example.com": {}}
	svc.mu.Unlock()
	svc.forget()
	if svc.tableLoaded() {
		t.Fatal("forget must clear the table on the node that changed it, synchronously")
	}
}

// tableLoaded reports whether the host table is held, for the tests to read without racing.
func (s *Service) tableLoaded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hostTable != nil
}

func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
