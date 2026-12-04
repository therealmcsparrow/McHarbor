// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"io"
	"log/slog"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/agent"
)

// TestClientPoolExposesTheAgentPoolObserver keeps the agent-rpc bridge, which is handed the
// client pool, attached to the observer the agent transports actually feed.
func TestClientPoolExposesTheAgentPoolObserver(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	agents := agent.NewAgentPool(logger)
	pool := NewClientPool(nil, agents, logger)
	if got := pool.FrameObserver(); got == nil || got != agents.FrameObserver() {
		t.Fatalf("FrameObserver() = %p, want the agent pool's %p", got, agents.FrameObserver())
	}
	if NewClientPool(nil, nil, logger).FrameObserver() != nil {
		t.Fatal("a client pool without an agent pool has no observer")
	}
}
