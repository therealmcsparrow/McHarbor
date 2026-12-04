// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package demo

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestStartAgentsNamesAMissingHandler guards the required agent WebSocket
// contract: without it demo mode fails with its named error before it opens a
// listener, rather than with a nil handler at the first simulated agent.
func TestStartAgentsNamesAMissingHandler(t *testing.T) {
	rt := &Runtime{}
	err := rt.startAgents(context.Background(), &router.AppDeps{}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if !errors.Is(err, ErrNoAgentHandler) {
		t.Fatalf("startAgents without a handler = %v, want ErrNoAgentHandler", err)
	}
}
