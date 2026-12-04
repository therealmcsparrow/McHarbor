// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"io"
	"log/slog"
	"sync"
	"testing"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// TestTransportBuiltWithoutAnObserverDropsFrames is the nil-safe absence case: a transport
// nobody handed an observer must not panic on an observable frame.
func TestTransportBuiltWithoutAnObserverDropsFrames(t *testing.T) {
	tr := NewAgentTransport(&AgentConnection{EnvID: "env-1"}, nil, quietLogger())
	tr.dispatchComputeEvent(&WSMessage{Type: MsgVMEvent, VM: &VMPayload{Event: &VMEvent{VMID: "vm-1"}}})
}

// TestPoolObserverReachesTransportsBuiltWithIt guards the construction path: the receiver
// attached to the pool's observer sees what a transport built with it dispatches, and a second
// pool's observer does not, which is what a process-wide slot could not promise.
func TestPoolObserverReachesTransportsBuiltWithIt(t *testing.T) {
	pool, other := NewAgentPool(quietLogger()), NewAgentPool(quietLogger())
	var mu sync.Mutex
	var seen, foreign []string
	pool.FrameObserver().Attach(func(envID, msgType string, _ []byte) {
		mu.Lock()
		seen = append(seen, envID+"|"+msgType)
		mu.Unlock()
	})
	other.FrameObserver().Attach(func(envID, msgType string, _ []byte) {
		mu.Lock()
		foreign = append(foreign, envID+"|"+msgType)
		mu.Unlock()
	})

	tr := NewAgentTransport(&AgentConnection{EnvID: "env-3"}, nil, quietLogger(), WithFrameObserver(pool.FrameObserver()))
	tr.dispatchComputeEvent(&WSMessage{Type: MsgVMEvent, VM: &VMPayload{Event: &VMEvent{VMID: "vm-1"}}})
	pool.NotifyConnected("env-3")

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "env-3|"+MsgVMEvent || seen[1] != "env-3|"+MsgAgentConnected {
		t.Fatalf("pool observer saw %v, want the guest event then agent_connected", seen)
	}
	if len(foreign) != 0 {
		t.Fatalf("another pool's observer saw %v; observers must not be shared", foreign)
	}
}

// TestObserverDetachStopsDelivery covers Attach(nil), which tests and shutdown rely on.
func TestObserverDetachStopsDelivery(t *testing.T) {
	obs := NewFrameObserver()
	n := 0
	obs.Attach(func(string, string, []byte) { n++ })
	obs.Connected("env-1")
	obs.Attach(nil)
	obs.Connected("env-1")
	if n != 1 {
		t.Fatalf("receiver ran %d times, want 1", n)
	}
}

// TestPoolBuiltTransportCarriesThePoolObserver is the guard for the production path: the agent
// handler builds every transport through the pool, so a transport that lost its observer would
// silently stop feeding plugins.
func TestPoolBuiltTransportCarriesThePoolObserver(t *testing.T) {
	pool := NewAgentPool(quietLogger())
	seen := 0
	pool.FrameObserver().Attach(func(string, string, []byte) { seen++ })
	tr := pool.NewTransport(&AgentConnection{EnvID: "env-1"}, nil, quietLogger())
	tr.dispatchComputeEvent(&WSMessage{Type: MsgVMEvent, VM: &VMPayload{Event: &VMEvent{VMID: "vm-1"}}})
	if seen != 1 {
		t.Fatalf("the pool's receiver saw %d frames from its own transport, want 1", seen)
	}
}
