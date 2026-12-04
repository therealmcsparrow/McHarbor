// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"io"
	"log/slog"
	"sort"
	"testing"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
)

type fakeOwners struct {
	self   string
	owners []nodelink.Owner
}

func (f fakeOwners) List(context.Context) ([]nodelink.Owner, error) { return f.owners, nil }
func (f fakeOwners) NodeID() string                                 { return f.self }

// remoteAgentFixture is a pool holding env-local itself and resolving env-remote through a
// relayed connection, as node-b's pool does in active/active.
func remoteAgentFixture(t *testing.T) (*coreagent.AgentPool, *AgentUpdater) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool := coreagent.NewAgentPool(logger)
	pool.Register("env-local", &coreagent.AgentConnection{EnvID: "env-local", OS: "linux", Arch: "amd64", Version: "2026.09.01"})
	remote := &coreagent.AgentConnection{EnvID: "env-remote", OS: "linux", Arch: "arm64", Version: "2026.09.01", ServerURL: "https://node-a.example"}
	remote.Transport = coreagent.NewAgentTransport(remote, nil, logger)
	pool.SetRemoteResolver(func(envID string) (*coreagent.AgentConnection, bool) {
		if envID == "env-remote" {
			return remote, true
		}
		return nil, false
	})
	return pool, NewAgentUpdater(pool, logger, nil, fakeBins{})
}

// TestOperatorSweepReachesAgentsOtherNodesHold is item 3 for the self-update: the operator's
// fleet includes an agent another node holds, with the identity its node relayed, while the
// scheduled sweep's set stays this node's own.
func TestOperatorSweepReachesAgentsOtherNodesHold(t *testing.T) {
	_, u := remoteAgentFixture(t)
	owners := fakeOwners{self: "node-b", owners: []nodelink.Owner{
		{EnvID: "env-local", NodeID: "node-b"},
		{EnvID: "env-remote", NodeID: "node-a"},
	}}
	u.SetRemoteAgents(func(ctx context.Context) []string { return remoteAgentEnvIDs(ctx, owners, nil) })

	fleet := u.fleet(context.Background())
	ids := make([]string, 0, len(fleet))
	for i := range fleet {
		ids = append(ids, fleet[i].EnvID)
		if fleet[i].EnvID == "env-remote" && (fleet[i].Arch != "arm64" || fleet[i].ServerURL != "https://node-a.example") {
			t.Fatalf("a relayed agent must keep the identity its node sent, got arch %q server %q", fleet[i].Arch, fleet[i].ServerURL)
		}
	}
	sort.Strings(ids)
	if len(ids) != 2 || ids[0] != "env-local" || ids[1] != "env-remote" {
		t.Fatalf("the operator's fleet must hold both agents once, got %v", ids)
	}
	if local := u.pool.List(); len(local) != 1 {
		t.Fatalf("the scheduled sweep's own set must stay local, got %d agents", len(local))
	}
	if ref, ok := u.connection("env-remote"); !ok || ref.Arch != "arm64" {
		t.Fatalf("a return must find an agent another node holds, got %+v %v", ref, ok)
	}
}

// TestRemoteAgentEnvIDsSkipsThisNode keeps the lease list from naming this node's own agents.
func TestRemoteAgentEnvIDsSkipsThisNode(t *testing.T) {
	got := remoteAgentEnvIDs(context.Background(), fakeOwners{self: "node-b", owners: []nodelink.Owner{
		{EnvID: "a", NodeID: "node-b"}, {EnvID: "b", NodeID: "node-a"}, {EnvID: "c", NodeID: "node-c"},
	}}, nil)
	if len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("want the agents other nodes hold, got %v", got)
	}
}

// TestFleetWithoutRemoteListingIsLocal keeps a single-node install exactly as before.
func TestFleetWithoutRemoteListingIsLocal(t *testing.T) {
	_, u := remoteAgentFixture(t)
	if fleet := u.fleet(context.Background()); len(fleet) != 1 || fleet[0].EnvID != "env-local" {
		t.Fatalf("with no lease listing the fleet is this node's agents, got %d", len(fleet))
	}
	if _, ok := u.connection("env-remote"); ok {
		t.Fatal("with no lease listing a return must not reach past this node")
	}
}
