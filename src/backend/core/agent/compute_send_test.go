// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestAFailedWriteIsASendErrorNotARefusal: when the socket will not take the request, the agent
// was never asked. Call and the typed image fetch say so with ErrAgentSend, which the plugin
// bridge reports as "not reached" rather than as the agent refusing.
func TestAFailedWriteIsASendErrorNotARefusal(t *testing.T) {
	agent := &familyAgent{}
	srv := agent.serve(t)
	t.Cleanup(srv.Close)
	ws, _, err := dialWS("ws" + strings.TrimPrefix(srv.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	closeIgnoring(ws) // the socket is gone; no read loop runs, so only the write can notice
	conn := &AgentConnection{EnvID: "env-1", Version: "2026.09.01", Build: "209912312359", Conn: ws}
	tr := NewAgentTransport(conn, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	conn.Transport = tr

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := tr.Call(ctx, "env-1", MsgComputeProbeRequest, nil, nil); !errors.Is(err, ErrAgentSend) {
		t.Fatalf("Call over a dead socket = %v, want ErrAgentSend", err)
	}
	if _, err := tr.ImageFetch(ctx, typedFetch, nil); !errors.Is(err, ErrAgentSend) {
		t.Fatalf("ImageFetch over a dead socket = %v, want ErrAgentSend", err)
	}
}
