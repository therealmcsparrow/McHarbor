// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/rs/xid"
)

// eventSink records what a node's cluster-event receiver was handed.
type eventSink struct {
	mu   sync.Mutex
	from []string
	msgs [][]byte
	fail error
}

func (s *eventSink) ReceiveClusterEvent(_ context.Context, from string, msg []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	s.from = append(s.from, from)
	s.msgs = append(s.msgs, append([]byte(nil), msg...))
	return nil
}

func (s *eventSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.msgs)
}

type eventNode struct {
	link *Link
	srv  *httptest.Server
	sink *eventSink
}

func newEventNode(t *testing.T, id string) *eventNode {
	t.Helper()
	n := &eventNode{srv: httptest.NewServer(nil), sink: &eventSink{}}
	t.Cleanup(n.srv.Close)
	n.link = New(NewOwners(migrated(t), id, n.srv.URL), NewSigner("shared-secret"), noAgents{}, quiet())
	n.link.SetRequireTLS(false) // an httptest peer is plain http; production requires TLS
	n.link.SetClusterEventReceiver(n.sink)
	n.srv.Config.Handler = http.HandlerFunc(n.link.ServeClusterEvent)
	return n
}

// eventCluster is n nodes, each listing every node (itself included) as live.
func eventCluster(t *testing.T, ids ...string) map[string]*eventNode {
	t.Helper()
	nodes := map[string]*eventNode{}
	for _, id := range ids {
		nodes[id] = newEventNode(t, id)
	}
	peers := func(context.Context) ([]Peer, error) {
		out := []Peer{}
		for _, id := range ids {
			out = append(out, Peer{NodeID: id, AdvertiseURL: nodes[id].srv.URL})
		}
		return out, nil
	}
	for _, n := range nodes {
		n.link.SetPeers(peers)
	}
	return nodes
}

func signedEvent(t *testing.T, s *Signer, url string, claims Claims, body []byte) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url+clusterEventRoute, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	mustSign(t, s, req, claims, xid.New().String(), hex.EncodeToString(sum[:]))
	return req
}

func eventClaims(from, to string) Claims {
	return Claims{Hop: HopClusterEvent, NodeID: from, Audience: to, Method: http.MethodPost, Path: clusterEventClaimPath}
}

// TestClusterEventFansOutToEveryLivePeer: one broadcast reaches every other live node, each
// told by the signature which node sent it, and never the sender itself.
func TestClusterEventFansOutToEveryLivePeer(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b", "node-c")
	msg := []byte(`{"v":1,"id":"e1"}`)
	if err := nodes["node-a"].link.BroadcastClusterEvent(context.Background(), msg); err != nil {
		t.Fatalf("broadcast: %v", err)
	}
	for _, id := range []string{"node-b", "node-c"} {
		sink := nodes[id].sink
		if sink.count() != 1 || sink.from[0] != "node-a" || !bytes.Equal(sink.msgs[0], msg) {
			t.Fatalf("%s received %d events from %v", id, sink.count(), sink.from)
		}
	}
	if n := nodes["node-a"].sink.count(); n != 0 {
		t.Fatalf("the sender delivered %d events to itself", n)
	}
}

// TestClusterEventLoneNodeSendsNothing: with no other live node a broadcast is a quiet no-op,
// which is what keeps a single-node install exactly as it was.
func TestClusterEventLoneNodeSendsNothing(t *testing.T) {
	nodes := eventCluster(t, "node-a")
	if err := nodes["node-a"].link.BroadcastClusterEvent(context.Background(), []byte(`{}`)); err != nil {
		t.Fatalf("a lone node must not fail: %v", err)
	}
	var unwired *Link
	if err := unwired.BroadcastClusterEvent(context.Background(), []byte(`{}`)); err != nil {
		t.Fatalf("a nil link must not fail: %v", err)
	}
}

// TestClusterEventReportsAnUnreachablePeer: a peer that cannot be reached is an error the
// bridge counts, while the reachable peers still get the event.
func TestClusterEventReportsAnUnreachablePeer(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	nodes["node-a"].link.SetPeers(func(context.Context) ([]Peer, error) {
		return []Peer{{NodeID: "node-b", AdvertiseURL: nodes["node-b"].srv.URL}, {NodeID: "node-d", AdvertiseURL: "http://127.0.0.1:1"}}, nil
	})
	if err := nodes["node-a"].link.BroadcastClusterEvent(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("an unreachable peer must be reported")
	}
	if nodes["node-b"].sink.count() != 1 {
		t.Fatal("the reachable peer must still receive the event")
	}
}

// TestClusterEventRefusesABrowser: a correctly signed call that carries an Origin header is
// refused before anything else runs.
func TestClusterEventRefusesABrowser(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	req := signedEvent(t, NewSigner("shared-secret"), nodes["node-a"].srv.URL, eventClaims("node-b", "node-a"), []byte(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	if code := statusOf(t, req); code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
	if nodes["node-a"].sink.count() != 0 {
		t.Fatal("a browser request reached the receiver")
	}
}

// TestClusterEventRefusesWhatIsNotSignedForIt: unsigned, signed with another secret, signed
// for another hop, or from a node that is not live, nothing reaches the receiver.
func TestClusterEventRefusesWhatIsNotSignedForIt(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	url := nodes["node-a"].srv.URL
	body := []byte(`{}`)

	unsigned, err := http.NewRequest(http.MethodPost, url+clusterEventRoute, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	trigger := eventClaims("node-b", "node-a")
	trigger.Hop, trigger.Path = HopWorkflowTrigger, triggerFireClaimPath
	cases := map[string]struct {
		req  *http.Request
		want int
	}{
		"unsigned":         {unsigned, http.StatusUnauthorized},
		"wrong secret":     {signedEvent(t, NewSigner("not-the-secret"), url, eventClaims("node-b", "node-a"), body), http.StatusUnauthorized},
		"another hop":      {signedEvent(t, NewSigner("shared-secret"), url, trigger, body), http.StatusUnauthorized},
		"another audience": {signedEvent(t, NewSigner("shared-secret"), url, eventClaims("node-b", "node-c"), body), http.StatusUnauthorized},
		"not a live node":  {signedEvent(t, NewSigner("shared-secret"), url, eventClaims("node-z", "node-a"), body), http.StatusForbidden},
	}
	for name, tc := range cases {
		if code := statusOf(t, tc.req); code != tc.want {
			t.Errorf("%s: status = %d, want %d", name, code, tc.want)
		}
	}
	if n := nodes["node-a"].sink.count(); n != 0 {
		t.Fatalf("%d refused requests reached the receiver", n)
	}
}

// TestClusterEventReceiverRefusalIsNotADelivery: an envelope the receiving bridge refuses
// answers 400, which the sender reports.
func TestClusterEventReceiverRefusalIsNotADelivery(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	nodes["node-b"].sink.fail = errors.New("not shared here")
	if err := nodes["node-a"].link.BroadcastClusterEvent(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("a refused event must be reported to the sender")
	}
}
