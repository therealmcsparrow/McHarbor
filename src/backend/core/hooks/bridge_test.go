// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hooks_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

type bridged struct {
	PageID string `json:"pageId"`
	N      int    `json:"n"`
}

var bridgedEvent = hooks.NewEvent[bridged]("test.bridged")

var unsharedEvent = hooks.NewEvent[bridged]("test.unshared")

// mesh is an in-process cluster transport: a broadcast from one node is handed to every
// other node's bridge as the signed sender would be, and each node's sends are counted.
type mesh struct {
	mu    sync.Mutex
	nodes map[string]*hooks.Bridge
	sent  map[string]int
}

func newMesh() *mesh { return &mesh{nodes: map[string]*hooks.Bridge{}, sent: map[string]int{}} }

func (m *mesh) sends(node string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sent[node]
}

type meshTransport struct {
	m    *mesh
	self string
}

func (t meshTransport) BroadcastClusterEvent(ctx context.Context, msg []byte) error {
	t.m.mu.Lock()
	t.m.sent[t.self]++
	peers := map[string]*hooks.Bridge{}
	for id, br := range t.m.nodes {
		if id != t.self {
			peers[id] = br
		}
	}
	t.m.mu.Unlock()
	var errs []error
	for _, br := range peers {
		errs = append(errs, br.ReceiveClusterEvent(ctx, t.self, msg))
	}
	return errors.Join(errs...)
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newBridge(t *testing.T, bus *hooks.Bus, node string, tr hooks.ClusterTransport, opts ...hooks.BridgeOption) *hooks.Bridge {
	t.Helper()
	br, err := hooks.NewBridge(bus, node, tr, append([]hooks.BridgeOption{hooks.WithBridgeLogger(quietLogger())}, opts...)...)
	if err != nil {
		t.Fatalf("new bridge: %v", err)
	}
	t.Cleanup(func() {
		if err := br.Close(context.Background()); err != nil {
			t.Errorf("close bridge: %v", err)
		}
	})
	return br
}

// meshNode is one node: its bus, its bridge sharing bridgedEvent, and what its subscriber saw.
type meshNode struct {
	bus    *hooks.Bus
	bridge *hooks.Bridge
	got    chan bridged
	remote chan string
}

func joinMesh(t *testing.T, m *mesh, id string) *meshNode {
	t.Helper()
	n := &meshNode{bus: newBus(t), got: make(chan bridged, 64), remote: make(chan string, 64)}
	n.bridge = newBridge(t, n.bus, id, meshTransport{m: m, self: id})
	if err := hooks.ShareEvent(n.bridge, bridgedEvent); err != nil {
		t.Fatalf("share: %v", err)
	}
	mustSub(t, n.bus, bridgedEvent, func(ctx context.Context, v bridged) {
		origin, _ := hooks.RemoteOrigin(ctx)
		n.remote <- origin
		n.got <- v
	})
	m.mu.Lock()
	m.nodes[id] = n.bridge
	m.mu.Unlock()
	return n
}

func receive(t *testing.T, ch <-chan bridged) bridged {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("the event never arrived")
		return bridged{}
	}
}

func nothingMore(t *testing.T, ch <-chan bridged) {
	t.Helper()
	select {
	case v := <-ch:
		t.Fatalf("an extra delivery arrived: %+v", v)
	case <-time.After(150 * time.Millisecond):
	}
}

// TestBridgeFansOutTheSameTypedEventToEveryNode: an event published on one node reaches
// every other node's subscribers as the same typed value, marked as remote, exactly once,
// and the publisher's own subscriber sees it once, as local.
func TestBridgeFansOutTheSameTypedEventToEveryNode(t *testing.T) {
	m := newMesh()
	a, b, c := joinMesh(t, m, "node-a"), joinMesh(t, m, "node-b"), joinMesh(t, m, "node-c")

	want := bridged{PageID: "p1", N: 7}
	hooks.Publish(a.bus, bridgedEvent, want)

	if got := receive(t, a.got); got != want {
		t.Fatalf("local delivery: got %+v, want %+v", got, want)
	}
	if origin := <-a.remote; origin != "" {
		t.Fatalf("a local publish must not look remote, got origin %q", origin)
	}
	for name, n := range map[string]*meshNode{"node-b": b, "node-c": c} {
		if got := receive(t, n.got); got != want {
			t.Fatalf("%s: got %+v, want %+v", name, got, want)
		}
		if origin := <-n.remote; origin != "node-a" {
			t.Fatalf("%s: remote origin = %q, want node-a", name, origin)
		}
	}
	for _, n := range []*meshNode{a, b, c} {
		nothingMore(t, n.got)
	}
}

// TestBridgeNeverRebroadcastsWhatItReceived: the receiving nodes deliver the event locally
// but send nothing themselves, so a cluster cannot echo one event around forever.
func TestBridgeNeverRebroadcastsWhatItReceived(t *testing.T) {
	m := newMesh()
	a, b := joinMesh(t, m, "node-a"), joinMesh(t, m, "node-b")

	hooks.Publish(a.bus, bridgedEvent, bridged{PageID: "p1"})
	receive(t, b.got)
	receive(t, a.got)
	nothingMore(t, a.got)

	if n := m.sends("node-a"); n != 1 {
		t.Fatalf("node-a sent %d times, want 1", n)
	}
	if n := m.sends("node-b"); n != 0 {
		t.Fatalf("node-b re-broadcast a received event %d times", n)
	}
}

// TestBridgeDedupesByEventID: the same envelope delivered twice (a retry, a duplicate path)
// reaches subscribers once.
func TestBridgeDedupesByEventID(t *testing.T) {
	capture := &captureTransport{}
	sender := newBridge(t, newBus(t), "node-a", capture)
	if err := hooks.ShareEvent(sender, bridgedEvent); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(senderBus(t, sender), bridgedEvent, bridged{PageID: "p1"})
	msg := capture.wait(t)

	bus := newBus(t)
	got := make(chan bridged, 8)
	mustSub(t, bus, bridgedEvent, func(_ context.Context, v bridged) { got <- v })
	rx := newBridge(t, bus, "node-b", &captureTransport{})
	if err := hooks.ShareEvent(rx, bridgedEvent); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := rx.ReceiveClusterEvent(context.Background(), "node-a", msg); err != nil {
			t.Fatalf("receive: %v", err)
		}
	}
	receive(t, got)
	nothingMore(t, got)
	if d := rx.Duplicates(); d != 2 {
		t.Fatalf("duplicates = %d, want 2", d)
	}
}

// TestBridgeRefusesWhatItCannotTrust: an envelope claiming another origin than the signed
// sender, one naming this node as origin, an unshared event or garbage is not delivered.
func TestBridgeRefusesWhatItCannotTrust(t *testing.T) {
	capture := &captureTransport{}
	sender := newBridge(t, newBus(t), "node-a", capture)
	if err := hooks.ShareEvent(sender, bridgedEvent); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(senderBus(t, sender), bridgedEvent, bridged{PageID: "p1"})
	fromA := capture.wait(t)

	bus := newBus(t)
	got := make(chan bridged, 8)
	mustSub(t, bus, bridgedEvent, func(_ context.Context, v bridged) { got <- v })
	mustSub(t, bus, unsharedEvent, func(_ context.Context, v bridged) { got <- v })
	rx := newBridge(t, bus, "node-b", &captureTransport{})
	if err := hooks.ShareEvent(rx, bridgedEvent); err != nil {
		t.Fatal(err)
	}

	var env map[string]any
	if err := json.Unmarshal(fromA, &env); err != nil {
		t.Fatal(err)
	}
	rewrite := func(k string, v any) []byte {
		cp := map[string]any{}
		for kk, vv := range env {
			cp[kk] = vv
		}
		cp[k] = v
		cp["id"] = k + "-rewritten"
		raw, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	cases := map[string]struct {
		from string
		msg  []byte
	}{
		"origin is not the signed sender": {"node-c", fromA},
		"origin is this node":             {"node-b", rewrite("origin", "node-b")},
		"event is not shared here":        {"node-a", rewrite("event", unsharedEvent.Name())},
		"not an envelope":                 {"node-a", []byte(`{"v":1`)},
		"no id":                           {"node-a", noID(t, env)},
		"larger than the limit":           {"node-a", rewrite("payload", map[string]any{"pageId": strings.Repeat("x", 70<<10)})},
	}
	for name, tc := range cases {
		if err := rx.ReceiveClusterEvent(context.Background(), tc.from, tc.msg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	nothingMore(t, got)
}

// TestBridgeQueueIsBoundedDropsOldestAndNeverBlocks: while the transport is stuck, the
// publisher's subscriber keeps returning, the queue keeps only the newest events, and the
// drop counter says how many went.
func TestBridgeQueueIsBoundedDropsOldestAndNeverBlocks(t *testing.T) {
	stuck := &stuckTransport{release: make(chan struct{}), inFlight: make(chan struct{}, 1), got: make(chan []byte, 16)}
	bus := newBus(t, hooks.WithWorkers(1))
	br := newBridge(t, bus, "node-a", stuck, hooks.WithBridgeQueue(2))
	if err := hooks.ShareEvent(br, bridgedEvent); err != nil {
		t.Fatal(err)
	}

	hooks.Publish(bus, bridgedEvent, bridged{N: 1})
	select {
	case <-stuck.inFlight:
	case <-time.After(2 * time.Second):
		t.Fatal("the first event never reached the transport")
	}
	for n := 2; n <= 6; n++ {
		hooks.Publish(bus, bridgedEvent, bridged{N: n})
	}
	deadline := time.Now().Add(2 * time.Second)
	for br.Dropped() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if d := br.Dropped(); d != 3 {
		t.Fatalf("dropped = %d, want 3 (events 2, 3 and 4)", d)
	}
	close(stuck.release)

	var order []int
	for range 3 {
		select {
		case raw := <-stuck.got:
			order = append(order, payloadN(t, raw))
		case <-time.After(2 * time.Second):
			t.Fatalf("only %v reached the transport", order)
		}
	}
	if want := []int{1, 5, 6}; !equalInts(order, want) {
		t.Fatalf("sent %v, want %v: a full queue drops its oldest events, not the newest", order, want)
	}
}

// TestBridgeSendsOnlySharedEvents: an event nobody opted in for never leaves the node.
func TestBridgeSendsOnlySharedEvents(t *testing.T) {
	capture := &captureTransport{}
	bus := newBus(t)
	br := newBridge(t, bus, "node-a", capture)
	if err := hooks.ShareEvent(br, bridgedEvent); err != nil {
		t.Fatal(err)
	}
	mustSub(t, bus, unsharedEvent, func(context.Context, bridged) {})
	hooks.Publish(bus, unsharedEvent, bridged{PageID: "local only"})
	time.Sleep(100 * time.Millisecond)
	if n := capture.count(); n != 0 {
		t.Fatalf("an unshared event was sent %d times", n)
	}
}

// TestBridgeAbsenceAndMisuse: missing pieces are named errors, a nil bridge is inert, and
// one event cannot be shared twice.
func TestBridgeAbsenceAndMisuse(t *testing.T) {
	if _, err := hooks.NewBridge(nil, "node-a", &captureTransport{}); !errors.Is(err, hooks.ErrNoBus) {
		t.Fatalf("nil bus: %v", err)
	}
	if _, err := hooks.NewBridge(newBus(t), "node-a", nil); !errors.Is(err, hooks.ErrNoTransport) {
		t.Fatalf("nil transport: %v", err)
	}
	if _, err := hooks.NewBridge(newBus(t), " ", &captureTransport{}); !errors.Is(err, hooks.ErrNoNodeID) {
		t.Fatalf("no node id: %v", err)
	}
	if err := hooks.ShareEvent[bridged](nil, bridgedEvent); !errors.Is(err, hooks.ErrNoBridge) {
		t.Fatalf("nil bridge: %v", err)
	}
	var none *hooks.Bridge
	if err := none.ReceiveClusterEvent(context.Background(), "node-a", []byte(`{}`)); !errors.Is(err, hooks.ErrNoBridge) {
		t.Fatalf("nil bridge receive: %v", err)
	}
	if none.Dropped() != 0 || none.Close(context.Background()) != nil {
		t.Fatal("a nil bridge must be inert")
	}
	br := newBridge(t, newBus(t), "node-a", &captureTransport{})
	if err := hooks.ShareEvent(br, bridgedEvent); err != nil {
		t.Fatal(err)
	}
	if err := hooks.ShareEvent(br, bridgedEvent); !errors.Is(err, hooks.ErrAlreadyShared) {
		t.Fatalf("second share: %v", err)
	}
}

// captureTransport records every broadcast.
type captureTransport struct {
	mu   sync.Mutex
	msgs [][]byte
	sig  chan struct{}
	once sync.Once
}

func (c *captureTransport) init() { c.once.Do(func() { c.sig = make(chan struct{}, 64) }) }

func (c *captureTransport) BroadcastClusterEvent(_ context.Context, msg []byte) error {
	c.init()
	c.mu.Lock()
	c.msgs = append(c.msgs, append([]byte(nil), msg...))
	c.mu.Unlock()
	c.sig <- struct{}{}
	return nil
}

func (c *captureTransport) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.msgs)
}

func (c *captureTransport) wait(t *testing.T) []byte {
	t.Helper()
	c.init()
	select {
	case <-c.sig:
	case <-time.After(2 * time.Second):
		t.Fatal("nothing was broadcast")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.msgs[len(c.msgs)-1]
}

// stuckTransport holds its first broadcast until release closes, reporting it in flight.
type stuckTransport struct {
	release  chan struct{}
	inFlight chan struct{}
	got      chan []byte
	once     sync.Once
}

func (s *stuckTransport) BroadcastClusterEvent(ctx context.Context, msg []byte) error {
	s.once.Do(func() {
		s.inFlight <- struct{}{}
		select {
		case <-s.release:
		case <-ctx.Done():
		}
	})
	s.got <- append([]byte(nil), msg...)
	return nil
}

func noID(t *testing.T, env map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"v": env["v"], "event": env["event"], "origin": env["origin"], "payload": env["payload"]})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func payloadN(t *testing.T, raw []byte) int {
	t.Helper()
	var env struct {
		Payload bridged `json:"payload"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return env.Payload.N
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// senderBus returns the bus a bridge was built on, so a test publishes where it shares.
func senderBus(t *testing.T, br *hooks.Bridge) *hooks.Bus {
	t.Helper()
	return br.Bus()
}
