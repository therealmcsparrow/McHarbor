// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// TestShellSocketRefusesAnOversizedFrame: a shell socket buffers each frame whole before
// decoding it, so a frame above maxShellFrame must end the read instead of being buffered.
func TestShellSocketRefusesAnOversizedFrame(t *testing.T) {
	// The default origin check admits the test dialer, which sends no Origin header.
	h := &Handler{upgrader: websocket.Upgrader{}}
	got := make(chan error, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := h.upgradeShell(w, r)
		if err != nil {
			got <- err
			return
		}
		defer func() { closeutil.Report(conn.Close(), "server conn") }()
		for range 2 {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				got <- err
				return
			}
			if len(msg) == 0 {
				got <- errors.New("empty frame")
				return
			}
			got <- nil
		}
	}))
	defer srv.Close()

	client, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if resp != nil && resp.Body != nil {
		closeutil.Report(resp.Body.Close(), "handshake body")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { closeutil.Report(client.Close(), "client conn") }()
	if err := client.WriteMessage(websocket.TextMessage, []byte(`{"type":"input","data":"ls\n"}`)); err != nil {
		t.Fatal(err)
	}
	if err := <-got; err != nil {
		t.Fatalf("an ordinary input frame was refused: %v", err)
	}
	if err := client.WriteMessage(websocket.TextMessage, []byte(strings.Repeat("a", maxShellFrame+1))); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-got:
		if !errors.Is(err, websocket.ErrReadLimit) {
			t.Fatalf("oversized frame read err = %v, want websocket.ErrReadLimit", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server never finished reading the oversized frame")
	}
}
