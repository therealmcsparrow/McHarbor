// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compute_console

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/agentrpc"
	"github.com/therealmcsparrow/mcharbor/core/httpx"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// movedStream is a console whose agent left for another node while it ran.
type movedStream struct{ endedStream }

func (movedStream) Err() string      { return "the agent for env-7 left node node-a" }
func (movedStream) AgentMoved() bool { return true }

type movedGateway struct{}

func (movedGateway) Available(context.Context, string) (bool, string) { return true, "" }

func (movedGateway) OpenConsole(context.Context, string, agentrpc.ConsoleRequest) (agentrpc.ConsoleStream, error) {
	done := make(chan struct{})
	close(done)
	return movedStream{endedStream{done: done}}, nil
}

// TestConsoleClosesWithTheMovedCodeWhenItsAgentMoved: the browser can only reopen a console on
// its own when the close code says the agent moved, so the gateway must send that code.
func TestConsoleClosesWithTheMovedCodeWhenItsAgentMoved(t *testing.T) {
	tickets, _ := store(t)
	h := &Handler{
		app:     &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
		tickets: tickets,
		gateway: movedGateway{},
		upgrader: websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
			return httpx.IsAllowedWebSocketOrigin(r, nil, false)
		}},
	}
	value, err := tickets.Issue(context.Background(), Ticket{UserID: "u1", EnvID: "env-7", GuestKind: "vm", GuestID: "v1", Kind: "vnc"})
	if err != nil {
		t.Fatal(err)
	}
	mux := chi.NewRouter()
	mux.Get("/console/{ticket}", h.HandleWS)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/console/"+value,
		http.Header{"Origin": {srv.URL}})
	if resp != nil && resp.Body != nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Log(cerr)
		}
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer teardownBody(t, conn)
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, _, err = conn.ReadMessage()
	var closeErr *websocket.CloseError
	if !errors.As(err, &closeErr) || closeErr.Code != coreagent.BrowserCloseAgentMoved {
		t.Fatalf("want close code %d for a moved agent, got %v", coreagent.BrowserCloseAgentMoved, err)
	}
	if !strings.Contains(closeErr.Text, "left node") {
		t.Fatalf("the reason must still reach the operator, got %q", closeErr.Text)
	}
}
