// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/agent"
)

// addAgent connects one more fake agent to the owning node and claims it there.
func (c *cluster) addAgent(t *testing.T, envID string) {
	t.Helper()
	fa := newFakeAgentWith(t, nil)
	ws, _, err := dialWS(nil, "ws"+strings.TrimPrefix(fa.srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial fake agent: %v", err)
	}
	t.Cleanup(func() { ignoreErr(ws.Close()) })
	conn := &agent.AgentConnection{EnvID: envID, Hostname: "host-" + envID, Version: "2026.09.01", Conn: ws}
	conn.Transport = c.pool.NewTransport(conn, nil, quiet())
	c.pool.Register(envID, conn)
	go func() { ignoreErr(conn.Transport.ReadLoop()) }()
	claimFor(t, c.owner.owners.database, envID, "node-a", c.ownerAt.URL)
}

func (l *Link) remoteCount() int {
	l.streamMu.Lock()
	defer l.streamMu.Unlock()
	return len(l.remotes)
}

func waitRelays(t *testing.T, l *Link, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(l.Relays()) != want {
		if time.Now().After(deadline) {
			t.Fatalf("the owner runs %d relays, want %d: %+v", len(l.Relays()), want, l.Relays())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestIdleStreamLinkIsClosedAndABusyOneIsKept is the idle bound: a link with no session for
// longer than streamIdleAfter is closed on both nodes, and one carrying a session never is.
func TestIdleStreamLinkIsClosedAndABusyOneIsKept(t *testing.T) {
	c := newCluster(t)
	conn := c.remote(t)
	waitRelays(t, c.owner, 1)

	if n := c.serving.reapIdle(time.Now()); n != 0 {
		t.Fatalf("a link used a moment ago must stay open, %d closed", n)
	}

	conn.Transport.StartExecSession("busy")
	if n := c.serving.reapIdle(time.Now().Add(streamIdleAfter + time.Minute)); n != 0 {
		t.Fatalf("a link carrying a session must stay open however old, %d closed", n)
	}
	conn.Transport.StopExecSession("busy")

	if n := c.serving.reapIdle(time.Now().Add(2*streamIdleAfter + time.Minute)); n != 1 {
		t.Fatalf("an idle link must be closed, %d closed", n)
	}
	waitClosed(t, conn.Transport.Done(), "the idle link closing on the asking node")
	waitRelays(t, c.owner, 0)
	if conn.Transport.AgentMoved() {
		t.Fatal("an idle close must not read as an agent move, or the node would start following it")
	}

	again := c.remote(t)
	if again == conn {
		t.Fatal("the next caller must get a fresh link, not the closed one")
	}
}

// TestRemoteLinksStayBounded is the cap on the asking side: past maxRemoteLinks an idle link
// is evicted for the new one, and when every link is busy the new one is refused rather than
// growing the set.
func TestRemoteLinksStayBounded(t *testing.T) {
	prev := maxRemoteLinks
	maxRemoteLinks = 2
	t.Cleanup(func() { maxRemoteLinks = prev })
	c := newCluster(t)
	for i := 2; i <= 6; i++ {
		c.addAgent(t, fmt.Sprintf("env-%d", i))
	}

	for _, env := range []string{"env-1", "env-2"} {
		conn, ok := c.serving.RemoteAgent(env)
		if !ok {
			t.Fatalf("%s must be reachable under the cap", env)
		}
		conn.Transport.StartExecSession("s-" + env)
	}
	if _, ok := c.serving.RemoteAgent("env-3"); ok {
		t.Fatal("a third link must be refused while both open links carry a session")
	}
	if n := c.serving.remoteCount(); n > maxRemoteLinks {
		t.Fatalf("the asking node holds %d links, cap is %d", n, maxRemoteLinks)
	}

	conn1, _ := c.serving.RemoteAgent("env-1")
	conn1.Transport.StopExecSession("s-env-1")
	for i := 3; i <= 6; i++ {
		env := fmt.Sprintf("env-%d", i)
		if _, ok := c.serving.RemoteAgent(env); !ok {
			t.Fatalf("%s must evict an idle link rather than be refused", env)
		}
		if n := c.serving.remoteCount(); n > maxRemoteLinks {
			t.Fatalf("the asking node holds %d links after %s, cap is %d", n, env, maxRemoteLinks)
		}
	}
	if _, ok := c.serving.RemoteAgent("env-2"); !ok {
		t.Fatal("the busy link must never be the one evicted")
	}
}

// TestOwnerKeepsOneRelayPerPeerPerAgent: a second link from the same node for the same agent
// replaces the first, and past maxRelays a new agent's link is refused.
func TestOwnerKeepsOneRelayPerPeerPerAgent(t *testing.T) {
	c := newCluster(t)
	c.addAgent(t, "env-2")
	first, err := c.serving.dialAgentStream(t.Context(), "env-1")
	if err != nil {
		t.Fatal(err)
	}
	waitRelays(t, c.owner, 1)
	second, err := c.serving.dialAgentStream(t.Context(), "env-1")
	if err != nil {
		t.Fatal(err)
	}
	waitClosed(t, first.conn.Transport.Done(), "the replaced link closing")
	waitRelays(t, c.owner, 1)
	select {
	case <-second.conn.Transport.Done():
		t.Fatal("the newer link must stay open")
	default:
	}

	prev := maxRelays
	maxRelays = 1
	t.Cleanup(func() { maxRelays = prev })
	if _, err := c.serving.dialAgentStream(t.Context(), "env-2"); err == nil {
		t.Fatal("past maxRelays the owner must refuse a new agent's link")
	}
	waitRelays(t, c.owner, 1)
}

// TestTransferRouteOutlivesTheRelayedLink is item 5: a route learned through one link is
// reused by the link opened after it closed.
func TestTransferRouteOutlivesTheRelayedLink(t *testing.T) {
	c := newCluster(t)
	conn := c.remote(t)
	conn.RememberTransferRoute("env-src", "https://10.1.2.3:8706/api/transfer/receive/x")
	if n := c.serving.reapIdle(time.Now().Add(streamIdleAfter + time.Minute)); n != 1 {
		t.Fatalf("want the idle link closed, %d closed", n)
	}
	waitClosed(t, conn.Transport.Done(), "the link closing")
	again := c.remote(t)
	if base, ok := again.ProvenTransferBase("env-src"); !ok || base != "https://10.1.2.3:8706" {
		t.Fatalf("the reopened link must reuse the learned route, got %q ok=%v", base, ok)
	}
}

// TestRelayedConsoleKnowsItsAgentMoved: a guest console on a relayed link ends marked as moved
// when the agent leaves its node, which is what makes the gateway send the reopen close code;
// a console the owner simply shut down is not.
func TestRelayedConsoleKnowsItsAgentMoved(t *testing.T) {
	c := newCluster(t)
	fastRetarget(t, c)
	conn := c.remote(t)
	session, err := conn.Transport.StartConsole(t.Context(), agent.ConsoleKindVNC, "vm", "v1", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.agent.waitFor(t, "console_start:"+session.ID)
	dropAgentFromOwner(c)
	waitClosed(t, session.Done(), "the console ending when its agent moved")
	if !session.AgentMoved() {
		t.Fatalf("the console must know its agent moved, reason %q", session.Err())
	}

	c2 := newCluster(t)
	conn2 := c2.remote(t)
	other, err := conn2.Transport.StartConsole(t.Context(), agent.ConsoleKindVNC, "vm", "v1", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	c2.agent.waitFor(t, "console_start:"+other.ID)
	c2.owner.CloseStreams()
	waitClosed(t, other.Done(), "the console ending at the owner's shutdown")
	if other.AgentMoved() {
		t.Fatal("an owner shutting down must not read as a move")
	}
}
