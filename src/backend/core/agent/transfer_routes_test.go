// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"fmt"
	"testing"
	"time"
)

// A route learned on one connection must survive that connection closing: a relayed link to
// another node is reopened for every burst of sessions, and the agent itself reconnects.
func TestTransferRouteSurvivesAReopenedConnection(t *testing.T) {
	pool := NewAgentPool(quietLogger())
	first := &AgentConnection{EnvID: "target", TransferCandidates: []string{"https://10.0.0.5:8706", "https://192.168.1.5:8706"}}
	pool.Register("target", first)
	first.RememberTransferRoute("source", "https://192.168.1.5:8706/api/transfer/receive/x?token=y")

	// The relayed (or reconnected) connection is a new value; only the pool's cache links them.
	reopened := &AgentConnection{EnvID: "target", TransferCandidates: []string{"https://10.0.0.5:8706", "https://192.168.1.5:8706"},
		Routes: pool.TransferRoutes()}
	got, ok := reopened.ProvenTransferBase("source")
	if !ok || got != "https://192.168.1.5:8706" {
		t.Fatalf("a reopened connection must reuse the learned route, got %q ok=%v", got, ok)
	}

	// A connection that no longer advertises the address re-probes instead of trusting it.
	moved := &AgentConnection{EnvID: "target", TransferCandidates: []string{"https://10.9.9.9:8706"}, Routes: pool.TransferRoutes()}
	if got, ok := moved.ProvenTransferBase("source"); ok {
		t.Fatalf("a route the target stopped advertising must not be reused, got %q", got)
	}

	reopened.ForgetTransferRoute("source")
	if _, ok := first.ProvenTransferBase("source"); ok {
		t.Fatal("forgetting a route on one connection must forget it for every connection of that target")
	}
}

func TestTransferRoutesExpireAndStayBounded(t *testing.T) {
	routes := NewTransferRoutes()
	now := time.Now()
	routes.put("target", "source", "https://a:1", now)
	if _, ok := routes.get("target", "source", now.Add(transferRouteTTL+time.Second)); ok {
		t.Fatal("a route past its TTL must not be returned")
	}
	for i := 0; i < maxTransferRoutes*2; i++ {
		routes.put(fmt.Sprintf("t%d", i), "s", "https://a:1", now)
	}
	if n := routes.len(); n > maxTransferRoutes {
		t.Fatalf("the route cache grew to %d entries, bound is %d", n, maxTransferRoutes)
	}
}
