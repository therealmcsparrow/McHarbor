// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

// TestTransferServerClosesIdleConnections: the direct transfer receiver listens on every
// interface, so a peer that opens a connection and goes quiet must not hold it forever.
func TestTransferServerClosesIdleConnections(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := NewTransferServer("127.0.0.1:0", "", "token", nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if s.server.IdleTimeout <= 0 || s.server.IdleTimeout != transferIdleTimeout {
		t.Fatalf("IdleTimeout = %v, want %v", s.server.IdleTimeout, transferIdleTimeout)
	}
	if s.server.ReadHeaderTimeout <= 0 {
		t.Fatal("ReadHeaderTimeout was dropped")
	}
}
