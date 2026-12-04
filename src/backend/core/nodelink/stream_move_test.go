// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/agent"
)

// ownerNode is one more node holding an agent for env-1, which is where an agent that
// left node-a reconnects in these tests.
type ownerNode struct {
	agent *fakeAgent
	pool  *agent.AgentPool
	link  *Link
	at    *httptest.Server
}

func newOwnerNode(t *testing.T, database *sql.DB, nodeID string, hook func(fa *fakeAgent, msg agent.WSMessage) bool) *ownerNode {
	t.Helper()
	fa := newFakeAgentWith(t, hook)
	ws, _, err := dialWS(nil, "ws"+strings.TrimPrefix(fa.srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial fake agent: %v", err)
	}
	conn := &agent.AgentConnection{EnvID: "env-1", Hostname: "host-on-" + nodeID, Version: "2026.09.01", Build: "209901010000", Conn: ws}
	pool := agent.NewAgentPool(quiet())
	transport := agent.NewAgentTransport(conn, nil, quiet(), agent.WithFrameObserver(pool.FrameObserver()))
	conn.Transport = transport
	pool.Register("env-1", conn)
	go func() { ignoreErr(transport.ReadLoop()) }()

	n := &ownerNode{agent: fa, pool: pool}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/internal/node/agent-stream/", func(w http.ResponseWriter, r *http.Request) {
		n.link.ServeAgentStream(w, r, strings.TrimPrefix(r.URL.Path, "/api/internal/node/agent-stream/"))
	})
	n.at = httptest.NewServer(mux)
	t.Cleanup(n.at.Close)
	n.link = New(NewOwners(database, nodeID, n.at.URL), NewSigner("shared-secret"), pool, quiet())
	n.link.SetRequireTLS(false)
	n.link.SetPeers(testPeers)
	t.Cleanup(func() {
		n.link.CloseStreams()
		ignoreErr(ws.Close())
	})
	return n
}

// moveLease hands env-1's lease to nodeID, as the agent's new node does when it registers.
func moveLease(t *testing.T, database *sql.DB, nodeID, advertise string) {
	t.Helper()
	if _, err := database.Exec(`DELETE FROM cluster_agent_owners WHERE environment_id = ?`, "env-1"); err != nil {
		t.Fatal(err)
	}
	claimFor(t, database, "env-1", nodeID, advertise)
}

// fastRetarget shortens the re-target poll for one test and waits out every follow the
// asking node started before restoring it.
func fastRetarget(t *testing.T, c *cluster) {
	t.Helper()
	old := retargetPoll
	retargetPoll = 20 * time.Millisecond
	t.Cleanup(func() {
		c.serving.CloseStreams()
		c.serving.retargetWG.Wait()
		retargetPoll = old
	})
}

// dropAgentFromOwner closes the agent's socket to node-a, which is what an agent does when
// it reconnects to another node.
func dropAgentFromOwner(c *cluster) {
	c.agent.mu.Lock()
	ignoreErr(c.agent.conn.Close())
	c.agent.mu.Unlock()
}

// TestStreamRelayFollowsAMovedAgentToItsNewNode is item 1 of the move contract: the asking
// node learns the agent moved (not that the link broke), re-targets to the new holder on
// its own, and a reopened session there keeps input and resize ordering.
func TestStreamRelayFollowsAMovedAgentToItsNewNode(t *testing.T) {
	c := newCluster(t)
	fastRetarget(t, c)
	database := c.owner.owners.database
	nodeC := newOwnerNode(t, database, "node-c", nil)

	conn := c.remote(t)
	session := conn.Transport.StartExecSession("s1")
	if err := conn.WriteJSON(agent.WSMessage{Type: agent.MsgExecStart, ID: "s1", ExecStart: &agent.ExecStartPayload{ExecID: "e1"}}); err != nil {
		t.Fatal(err)
	}
	c.agent.waitFor(t, "exec_start:s1")

	dropAgentFromOwner(c)
	waitClosed(t, session.DoneCh, "the session ending when the agent left node-a")
	waitClosed(t, conn.Transport.Done(), "the virtual connection ending")
	if !conn.Transport.AgentMoved() {
		t.Fatalf("a link the owner closed because the agent left must read as a move, reason %q", conn.Transport.CloseReason())
	}
	if !strings.Contains(session.Reason(), "left node node-a") {
		t.Fatalf("the session must name the node the agent left, got %q", session.Reason())
	}

	moveLease(t, database, "node-c", nodeC.at.URL)

	// The asking node dials node-c by itself, before anyone reopens anything.
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.serving.streamMu.Lock()
		ra := c.serving.remotes["env-1"]
		c.serving.streamMu.Unlock()
		if ra != nil && ra.owner == "node-c" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("node-b never followed the agent to node-c")
		}
		time.Sleep(10 * time.Millisecond)
	}

	reopened := c.remote(t)
	if reopened == conn || reopened.Hostname != "host-on-node-c" {
		t.Fatalf("the reopened session must reach node-c's agent, got %q", reopened.Hostname)
	}
	s2 := reopened.Transport.StartExecSession("s2")
	if err := reopened.WriteJSON(agent.WSMessage{Type: agent.MsgExecStart, ID: "s2", ExecStart: &agent.ExecStartPayload{ExecID: "e2"}}); err != nil {
		t.Fatal(err)
	}
	const inputs = 40
	for i := 0; i < inputs; i++ {
		if i == inputs/2 {
			if err := reopened.WriteJSON(agent.WSMessage{Type: agent.MsgExecResize, ID: "s2", ExecResize: &agent.ExecResizePayload{ExecID: "e2", Cols: 132, Rows: 50}}); err != nil {
				t.Fatal(err)
			}
		}
		if err := reopened.WriteJSON(agent.WSMessage{Type: agent.MsgExecInput, ID: "s2", StreamChunk: &agent.WSStreamChunk{Data: []byte(fmt.Sprintf("m%02d", i))}}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < inputs; i++ {
		if got, want := string(recv(t, s2.OutputCh, "exec output after the move")), fmt.Sprintf("m%02d", i); got != want {
			t.Fatalf("output %d arrived as %q, want %q", i, got, want)
		}
	}
	want := []string{"exec_start:s2"}
	for i := 0; i < inputs; i++ {
		if i == inputs/2 {
			want = append(want, "resize:132x50")
		}
		want = append(want, fmt.Sprintf("input:m%02d", i))
	}
	if got := nodeC.agent.snapshot(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("node-c's agent must see the reopened session exactly as typed\n got %v\nwant %v", got, want)
	}
}

// TestStreamRelayCloseReasonsStayDistinct is close-reason fidelity: an owner shutting down
// is not a move, so the asking node neither reads it as one nor starts following anything.
func TestStreamRelayCloseReasonsStayDistinct(t *testing.T) {
	c := newCluster(t)
	fastRetarget(t, c)
	conn := c.remote(t)
	session := conn.Transport.StartExecSession("s1")
	if err := conn.WriteJSON(agent.WSMessage{Type: agent.MsgExecStart, ID: "s1", ExecStart: &agent.ExecStartPayload{ExecID: "e1"}}); err != nil {
		t.Fatal(err)
	}
	c.agent.waitFor(t, "exec_start:s1")

	c.owner.CloseStreams()
	waitClosed(t, session.DoneCh, "the session ending when node-a shut down")
	waitClosed(t, conn.Transport.Done(), "the virtual connection ending")
	if conn.Transport.AgentMoved() {
		t.Fatal("an owner shutting down must not read as the agent moving")
	}
	if reason := session.Reason(); !strings.Contains(reason, "is shutting down") {
		t.Fatalf("the session must carry the owner's own reason, got %q", reason)
	}
	c.serving.streamMu.Lock()
	following := len(c.serving.retargeting)
	c.serving.streamMu.Unlock()
	if following != 0 {
		t.Fatalf("only a move is followed; a shutdown started %d follows", following)
	}
}

// observedFrames records what the process-wide plugin observer sees, per frame type.
type observedFrames struct {
	mu     sync.Mutex
	counts map[string]int
}

func observeFrames(t *testing.T, c *cluster) *observedFrames {
	t.Helper()
	o := &observedFrames{counts: map[string]int{}}
	obs := c.pool.FrameObserver()
	obs.Attach(func(_, msgType string, _ []byte) {
		o.mu.Lock()
		o.counts[msgType]++
		o.mu.Unlock()
	})
	t.Cleanup(func() { obs.Attach(nil) })
	return o
}

func (o *observedFrames) count(msgType string) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.counts[msgType]
}

// TestStreamRelayMirrorsProgressPushesOnly is item 2: an in-memory progress push reaches
// the observer on the node with a link (node-b) as well as on the owner, and a push the
// owner records in the shared database (a guest event) does not, so it is recorded once.
func TestStreamRelayMirrorsProgressPushesOnly(t *testing.T) {
	c := newCluster(t)
	observed := observeFrames(t, c)
	c.remote(t)

	c.agent.send(agent.WSMessage{Type: agent.MsgVMEvent, VM: &agent.VMPayload{VMID: "vm-1"}})
	c.agent.send(agent.WSMessage{Type: agent.MsgVMImportProgress, VM: &agent.VMPayload{VMID: "vm-1"}})
	c.agent.send(agent.WSMessage{Type: agent.MsgComputeMigrateProgress, Compute: &agent.ComputePayload{Operation: "migrate"}})

	deadline := time.Now().Add(5 * time.Second)
	for observed.count(agent.MsgVMImportProgress) < 2 || observed.count(agent.MsgComputeMigrateProgress) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("each progress push must reach both nodes' observers: import %d, migrate %d",
				observed.count(agent.MsgVMImportProgress), observed.count(agent.MsgComputeMigrateProgress))
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Anything mirrored would have arrived alongside the progress frames sent after it.
	if n := observed.count(agent.MsgVMEvent); n != 1 {
		t.Fatalf("a guest event is recorded by the owner alone, observed %d times", n)
	}
}

// TestStreamRelayMirroredPushesStayBoundedForASlowReader is item 2's backpressure: with
// the asking node not reading, mirrored pushes cost a fixed queue and counted drops, and
// the agent socket stays served.
func TestStreamRelayMirroredPushesStayBoundedForASlowReader(t *testing.T) {
	c := newCluster(t)

	header := http.Header{}
	signed := &http.Request{Header: header}
	empty := sha256.Sum256(nil)
	mustSign(t, c.serving.signer, signed, Claims{Hop: HopAgentStream, NodeID: "node-b", Audience: "node-a", EnvID: "env-1", Method: http.MethodGet, Path: streamClaimPath},
		xid.New().String(), hex.EncodeToString(empty[:]))
	dialer := websocket.Dialer{ReadBufferSize: 1024}
	stalled, _, err := dialWS(&dialer, "ws"+strings.TrimPrefix(c.ownerAt.URL, "http")+"/api/internal/node/agent-stream/env-1", header)
	if err != nil {
		t.Fatalf("dial the stream: %v", err)
	}
	defer closeIgnoring(stalled)
	var greeting hello
	if err := stalled.ReadJSON(&greeting); err != nil {
		t.Fatal(err)
	}
	if err := stalled.WriteJSON(agent.WSMessage{Type: agent.MsgExecStart, ID: "flood", ExecStart: &agent.ExecStartPayload{ExecID: "e1"}}); err != nil {
		t.Fatal(err)
	}
	c.agent.waitFor(t, "exec_start:flood")

	// Wedge the writer on the socket first, so nothing drains the push queue.
	chunk := []byte(strings.Repeat("x", 16*1024))
	for i := 0; i < 3000; i++ {
		c.agent.send(agent.WSMessage{Type: agent.MsgExecOutput, ID: "flood", StreamChunk: &agent.WSStreamChunk{Data: chunk}})
	}
	const pushes = 1000
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < pushes; i++ {
			c.agent.send(agent.WSMessage{Type: agent.MsgVMImportProgress, VM: &agent.VMPayload{VMID: fmt.Sprintf("vm-%d", i)}})
		}
	}()
	waitClosed(t, done, "the agent writing every push")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, supported, err := c.pool.Transport("env-1").HostStats(ctx); err != nil || !supported {
		t.Fatalf("mirrored pushes must not stall the agent socket: %v %v", supported, err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		relays := c.owner.Relays()
		if len(relays) != 1 {
			t.Fatalf("want one relay, got %+v", relays)
		}
		r := relays[0]
		if r.PushQueued > relayPushQueue {
			t.Fatalf("the push queue grew to %d, past its bound of %d", r.PushQueued, relayPushQueue)
		}
		if r.PushDropped > 0 && int64(r.PushQueued)+r.PushDropped >= pushes-relayPushQueue {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("a reader that never reads must cost dropped pushes, not memory: %+v", r)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestCrossNodeDiagnosticAndSelfUpdateReachARemoteAgent is item 3: the Test transfer probe
// and the agent self-update, issued on node-b through pool.Resolve exactly as the modules
// do, reach the agent node-a holds and bring its answers back.
func TestCrossNodeDiagnosticAndSelfUpdateReachARemoteAgent(t *testing.T) {
	c := newClusterWith(t, func(fa *fakeAgent, msg agent.WSMessage) bool {
		switch msg.Type {
		case agent.MsgTransferPrepare:
			fa.record("transfer_prepare:" + msg.Transfer.TransferID)
			fa.send(agent.WSMessage{Type: agent.MsgTransferReady, Transfer: &agent.TransferPayload{
				TransferID: msg.Transfer.TransferID, Success: true, URL: "https://host-1:8706/transfer",
				Receiver: &agent.TransferReceiverMarker{TransferID: msg.Transfer.TransferID, Kind: msg.Transfer.Kind, AgentMarker: "recv-1"}}})
			return true
		case agent.MsgTransferProbe:
			fa.record("transfer_probe:" + msg.Transfer.URL)
			fa.send(agent.WSMessage{Type: agent.MsgTransferResult, Transfer: &agent.TransferPayload{
				TransferID: msg.Transfer.TransferID, Success: true, StatusCode: http.StatusNoContent, ResponderAgentMarker: "recv-1"}})
			return true
		case agent.MsgAgentUpdateRequest:
			fa.record("agent_update:" + msg.AgentUpdate.Version)
			fa.send(agent.WSMessage{Type: agent.MsgAgentUpdateResponse, ID: msg.ID, AgentUpdate: &agent.AgentUpdatePayload{Success: true, Mode: "binary"}})
			return true
		}
		return false
	})

	// node-b's pool holds nothing; its remote resolver is the stream link, as main wires it.
	pool := agent.NewAgentPool(quiet())
	pool.SetRemoteResolver(c.serving.RemoteAgent)
	if _, local := pool.Get("env-1"); local {
		t.Fatal("node-b must not hold the agent itself")
	}
	conn, ok := pool.Resolve("env-1")
	if !ok || conn.Hostname != "host-1" {
		t.Fatalf("pool.Resolve on node-b must reach node-a's agent, got %v %+v", ok, conn)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	url, receiver, err := conn.Transport.PrepareProbe(ctx, "tx-1", "token-1")
	if err != nil || url != "https://host-1:8706/transfer" || receiver == nil || receiver.AgentMarker != "recv-1" {
		t.Fatalf("the probe receiver must be prepared across the hop: %q %+v %v", url, receiver, err)
	}
	status, marker, err := conn.Transport.StartTransferProbe(ctx, "tx-1", url, "token-1")
	if err != nil || status != http.StatusNoContent || marker != "recv-1" {
		t.Fatalf("the probe result must come back across the hop: %d %q %v", status, marker, err)
	}
	reply, err := conn.Transport.AgentUpdate(ctx, agent.AgentUpdatePayload{Version: "2026.12.01"})
	if err != nil || reply == nil || reply.Mode != "binary" {
		t.Fatalf("the self-update acknowledgement must come back across the hop: %+v %v", reply, err)
	}
	for _, entry := range []string{"transfer_prepare:tx-1", "transfer_probe:https://host-1:8706/transfer", "agent_update:2026.12.01"} {
		c.agent.waitFor(t, entry)
	}
}
