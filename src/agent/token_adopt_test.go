// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// fakeAuthServer answers the agent's auth message with accept, then closes the connection, and
// reports the token the agent presented.
func fakeAuthServer(t *testing.T, accept bool) (string, <-chan string) {
	t.Helper()
	tokens := make(chan string, 4)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer errlog.Close(conn)
		var msg WSMessage
		if err := conn.ReadJSON(&msg); err != nil || msg.Auth == nil {
			return
		}
		tokens <- msg.Auth.Token
		result := &AuthResultPayload{Success: accept, EnvID: "env1"}
		if !accept {
			result.Error = "invalid token"
		}
		if err := conn.WriteJSON(WSMessage{Type: MsgAuthResult, AuthResult: result}); err != nil {
			return
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, tokens
}

// TestEnvTokenIsSealedOnlyAfterAuthentication drives a real Connect against a fake McHarbor: a
// rejected token must never reach the seal, and an accepted one must, exactly once.
func TestEnvTokenIsSealedOnlyAfterAuthentication(t *testing.T) {
	for _, accept := range []bool{false, true} {
		dir := t.TempDir()
		url, tokens := fakeAuthServer(t, accept)
		h := fakeTokenHost(map[string]string{agentTokenEnv: testTokenA}, nil)
		res, err := resolveAgentToken(context.Background(), h, dir)
		if err != nil || !res.NeedsSeal() {
			t.Fatalf("resolve = %+v, %v", res, err)
		}
		logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
		cfg := Config{McHarborURL: url, AgentToken: res.Token, DockerHost: "tcp://127.0.0.1:1", DataDir: dir}
		agent := NewAgent(cfg, logger)
		calls := 0
		agent.SetAuthenticatedHook(func(ctx context.Context) {
			calls++
			adoptAgentToken(ctx, h, dir, res, logger)
		})

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		for range 2 {
			if err := agent.Connect(ctx); err == nil {
				t.Fatal("Connect returned nil although the server closed the connection")
			}
			if got := <-tokens; got != testTokenA {
				t.Fatalf("the agent presented %q", got)
			}
		}
		cancel()

		_, statErr := os.Stat(filepath.Join(dir, tokenSealName))
		if !accept {
			if calls != 0 || !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("a rejected token was sealed (hook calls %d, stat %v)", calls, statErr)
			}
			continue
		}
		if calls != 1 {
			t.Fatalf("the hook ran %d times over two authenticated connections, want 1", calls)
		}
		if tok, _, _, err := openTokenSeal(context.Background(), h, dir); err != nil || tok != testTokenA {
			t.Fatalf("the accepted token was not sealed: %q %v", tok, err)
		}
	}
}
