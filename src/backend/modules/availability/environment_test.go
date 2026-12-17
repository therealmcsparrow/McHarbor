// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"errors"
	"testing"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
)

// TestEnvironmentStatus maps the connection state onto the four statuses: an agent that
// never connected is unknown, one that dropped is down, a stale or slow link is degraded,
// and a direct connection is up or down by whether its daemon answered.
func TestEnvironmentStatus(t *testing.T) {
	now := t0
	ping := 30 * time.Second
	fresh := coreagent.Keepalive{LastPing: now.Add(-5 * time.Second), LastPong: now.Add(-4 * time.Second), Latency: 40 * time.Millisecond}
	stale := coreagent.Keepalive{LastPing: now.Add(-5 * time.Second), LastPong: now.Add(-2 * time.Minute)}
	slow := coreagent.Keepalive{LastPing: now, LastPong: now, Latency: 3 * time.Second}
	cases := []struct {
		name string
		obs  envObs
		want string
	}{
		{"agent never connected", envObs{Agent: true}, StatusUnknown},
		{"agent dropped", envObs{Agent: true, EverConnected: true}, StatusDown},
		{"agent healthy", envObs{Agent: true, EverConnected: true, Connected: true, Keepalive: fresh}, StatusUp},
		{"agent keepalive stale", envObs{Agent: true, EverConnected: true, Connected: true, Keepalive: stale}, StatusDegraded},
		{"agent link slow", envObs{Agent: true, EverConnected: true, Connected: true, Keepalive: slow}, StatusDegraded},
		{"agent up, docker list failed", envObs{Agent: true, EverConnected: true, Connected: true, Keepalive: fresh, ListErr: errors.New("x")}, StatusDegraded},
		{"direct answered", envObs{}, StatusUp},
		{"direct unreachable", envObs{ListErr: errors.New("dial tcp")}, StatusDown},
	}
	for _, c := range cases {
		got, detail := environmentStatus(c.obs, ping, now)
		if got != c.want || detail == "" {
			t.Errorf("%s: %s (%q), want %s with a detail", c.name, got, detail, c.want)
		}
	}
}

// haReconciler is a reconcile on node-a whose agents are all held elsewhere or nowhere.
func haReconciler(t *testing.T, owner AgentOwner, listErr error) (*Reconciler, func(string) int) {
	t.Helper()
	database := newTestDB(t)
	r := NewReconciler(NewService(database), nil, nil, owner, "node-a", discardLogger())
	r.localAgent = func(context.Context, string) (coreagent.Keepalive, bool) { return coreagent.Keepalive{}, false }
	r.list = func(context.Context, string) ([]containerObs, error) {
		if listErr != nil {
			return nil, listErr
		}
		return []containerObs{{ID: "1", Name: "web", State: "running", Status: "Up"}}, nil
	}
	return r, func(where string) int { return countRows(t, database, where) }
}

var agentEnv = envRow{id: "e1", name: "e1", connType: "agent", everConnected: true}

// TestReconcileAgentHeldByAnotherNode: on a cluster, an agent connected to another node is
// online here, and its containers are listed through the forwarding pool, never offline.
func TestReconcileAgentHeldByAnotherNode(t *testing.T) {
	r, rows := haReconciler(t, func(context.Context, string) (string, bool, error) { return "node-b", true, nil }, nil)
	r.reconcileEnvironment(t.Context(), agentEnv, 30*time.Second)
	if rows("subject_type = 'environment' AND status = 'up' AND detail = 'online' AND ended_at IS NULL") != 1 {
		t.Fatal("an agent held by another node was not recorded online")
	}
	if rows("subject_type = 'container' AND subject_id = 'web' AND status = 'up'") != 1 {
		t.Fatal("the remote agent's containers were not listed through the pool")
	}
}

// TestReconcileAgentNobodyHolds: no live lease anywhere is a dropped agent.
func TestReconcileAgentNobodyHolds(t *testing.T) {
	r, rows := haReconciler(t, func(context.Context, string) (string, bool, error) { return "", false, nil }, nil)
	r.reconcileEnvironment(t.Context(), agentEnv, 30*time.Second)
	if rows("subject_type = 'environment' AND status = 'down' AND detail = 'offline'") != 1 {
		t.Fatal("an agent nobody holds was not recorded offline")
	}
}

// TestReconcileLeaseUnreadable: when the lease cannot be read the environment is left as
// recorded rather than guessed offline.
func TestReconcileLeaseUnreadable(t *testing.T) {
	r, rows := haReconciler(t, func(context.Context, string) (string, bool, error) { return "", false, errors.New("db gone") }, nil)
	r.reconcileEnvironment(t.Context(), agentEnv, 30*time.Second)
	if rows("1=1") != 0 {
		t.Fatal("an unreadable lease wrote a span")
	}
}

// TestUnreachableEnvironmentMarksContainersUnknown: when the environment cannot be listed
// its containers' state is unknown, so the outage is not counted as their uptime.
func TestUnreachableEnvironmentMarksContainersUnknown(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkUnknown(t.Context(), "e1", SubjectContainer, "environment unreachable", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if countRows(t, database, "status = 'unknown' AND ended_at IS NULL") != 1 {
		t.Fatal("the open container span did not turn unknown")
	}
}
