// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"log/slog"
	"testing"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/statshub"
)

// TestCollectorOptionsAreInPlaceAtConstruction checks the stats hub and the agent pool
// main.go passes as options (they used to be two setter calls) are set when the collector
// is returned, so its first sweep already reads through them.
func TestCollectorOptionsAreInPlaceAtConstruction(t *testing.T) {
	hub := &statshub.Hub{}
	pool := coreagent.NewAgentPool(slog.New(slog.DiscardHandler))
	c := NewCollectorWithCoordinator(nil, nil, slog.New(slog.DiscardHandler), nil, "", WithStatsHub(hub), WithAgentPool(pool))
	if c.hub != hub || c.agentPool != pool {
		t.Fatal("options were not applied at construction")
	}
	if bare := NewCollectorWithCoordinator(nil, nil, slog.New(slog.DiscardHandler), nil, ""); bare.hub != nil || bare.agentPool != nil {
		t.Fatal("a collector without options has a hub or pool")
	}
}
