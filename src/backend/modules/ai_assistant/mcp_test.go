// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
	ai_tools "github.com/therealmcsparrow/mcharbor/modules/ai_assistant/tools"
)

var (
	mcpToolsOnce sync.Once
	mcpWrites    atomic.Int32
)

// registerMCPTestTools adds one read tool and one write tool; the write tool
// counts real (non-dry-run) executions so a test can see whether it ran.
func registerMCPTestTools() {
	mcpToolsOnce.Do(func() {
		ai_tools.Register(&ai_tools.Tool{
			Name: "mcptest.read", Description: "read", ReadOnly: true,
			InputSchema: map[string]any{"type": "object"},
			Handler: func(context.Context, ai_tools.Scope, json.RawMessage) (any, error) {
				return map[string]string{"answer": "42"}, nil
			},
		})
		ai_tools.Register(&ai_tools.Tool{
			Name: "mcptest.write", Description: "write",
			InputSchema: map[string]any{"type": "object"},
			Handler: func(ctx context.Context, sc ai_tools.Scope, _ json.RawMessage) (any, error) {
				if sc.DryRun {
					return map[string]string{"plan": "restart web"}, nil
				}
				mcpWrites.Add(1)
				return map[string]string{"done": "restarted"}, nil
			},
		})
	})
}

func mcpFixture(t *testing.T) *MCPHandler {
	t.Helper()
	registerMCPTestTools()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"u1", "someone-else"} {
		if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"k1", "k2"} {
		if _, err := database.Exec(`INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes, expires_at, is_active, created_at, updated_at)
			VALUES (?, 'u1', ?, ?, 'p', '[]', NULL, 1, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`, key, key, "hash-"+key); err != nil {
			t.Fatal(err)
		}
	}
	app := &router.AppDeps{DB: database, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(database, "k")}
	svc := NewService(database, nil, nil, nil)
	return newMCPHandler(&Handler{app: app, svc: svc})
}

func mcpRequest(body string, withKey bool) *http.Request {
	return mcpRequestAs(body, withKey, &rbac.APIKeyPrincipal{KeyID: "k1", Name: "claude"}, "")
}

func mcpRequestAs(body string, withKey bool, key *rbac.APIKeyPrincipal, query string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/mcp"+query, strings.NewReader(body))
	ctx := context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "op"})
	if withKey {
		ctx = rbac.WithAPIKey(ctx, key)
	}
	return r.WithContext(ctx)
}

func decideReq(id string, withKey bool) *http.Request {
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", id)
	req := mcpRequest("", withKey)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rc))
}

func callMCP(t *testing.T, m *MCPHandler, body string) RPCResponse {
	t.Helper()
	w := httptest.NewRecorder()
	m.HandleMCP(w, mcpRequest(body, true))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var out RPCResponse
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return out
}

func toolText(t *testing.T, resp RPCResponse) (string, bool) {
	t.Helper()
	raw, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatal(err)
	}
	var res MCPCallResult
	if err := json.Unmarshal(raw, &res); err != nil || len(res.Content) == 0 {
		t.Fatalf("not a tool result: %s", raw)
	}
	return res.Content[0].Text, res.IsError
}

func TestMCPRefusesSessionsAndIsOffByDefault(t *testing.T) {
	m := mcpFixture(t)
	w := httptest.NewRecorder()
	m.HandleMCP(w, mcpRequest(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, false))
	if w.Code != http.StatusForbidden {
		t.Fatalf("a browser session must be refused, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	m.HandleMCP(w, mcpRequest(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, true))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("the endpoint must be off until switched on, got %d", w.Code)
	}
}

func TestMCPInitializeListAndReadCall(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	init := callMCP(t, m, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	if got := init.Result.(map[string]any)["protocolVersion"]; got != "2025-03-26" {
		t.Fatalf("protocol version %v", got)
	}
	list := callMCP(t, m, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	raw, err := json.Marshal(list.Result)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mcptest.read", "mcptest.write", mcpActionStatusTool} {
		if !strings.Contains(string(raw), `"`+want+`"`) {
			t.Fatalf("tools/list lacks %s", want)
		}
	}
	text, isErr := toolText(t, callMCP(t, m, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"mcptest.read"}}`))
	if isErr || !strings.Contains(text, "42") {
		t.Fatalf("read tool result %q (error %v)", text, isErr)
	}
	w := httptest.NewRecorder()
	m.HandleMCP(w, mcpRequest(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, true))
	if w.Code != http.StatusAccepted {
		t.Fatalf("a notification is answered 202, got %d", w.Code)
	}
	if resp := callMCP(t, m, `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`); resp.Error == nil || resp.Error.Code != rpcMethodNotFound {
		t.Fatalf("an unsupported method must be method-not-found, got %+v", resp)
	}
}

func TestMCPWriteToolIsHeldUntilApproved(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	before := mcpWrites.Load()
	text, isErr := toolText(t, callMCP(t, m, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mcptest.write","arguments":{}}}`))
	if isErr || !strings.Contains(text, "Held for approval") {
		t.Fatalf("a write tool must be held, got %q", text)
	}
	if mcpWrites.Load() != before {
		t.Fatal("a held write ran before anyone approved it")
	}
	pending, err := m.h.svc.PendingMCPActions(context.Background(), "u1")
	if err != nil || len(pending) != 1 {
		t.Fatalf("want one held action, got %d (%v)", len(pending), err)
	}
	if other, err := m.h.svc.PendingMCPActions(context.Background(), "someone-else"); err != nil || len(other) != 0 {
		t.Fatal("another user must not see the held action")
	}

	w := httptest.NewRecorder()
	m.HandleApproveMCPAction(w, decideReq(pending[0].ID, true))
	if w.Code != http.StatusForbidden || mcpWrites.Load() != before {
		t.Fatalf("an API key must never approve, not even its own action: %d", w.Code)
	}
	req := decideReq(pending[0].ID, false)
	w = httptest.NewRecorder()
	m.HandleApproveMCPAction(w, req)
	if w.Code != http.StatusOK || mcpWrites.Load() != before+1 {
		t.Fatalf("approval must run the tool once: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	m.HandleApproveMCPAction(w, req)
	if w.Code != http.StatusConflict || mcpWrites.Load() != before+1 {
		t.Fatalf("a second approval must not run it again: %d", w.Code)
	}

	status, _ := toolText(t, callMCP(t, m, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"`+mcpActionStatusTool+`","arguments":{"id":"`+pending[0].ID+`"}}}`))
	if !strings.Contains(status, `"executed"`) || !strings.Contains(status, "restarted") {
		t.Fatalf("status tool must report the run and its result, got %q", status)
	}
}

func TestMCPRateLimitPerKey(t *testing.T) {
	l := newMCPLimiter(2, time.Minute)
	now := time.Now()
	first, second, third := l.allow("k", now), l.allow("k", now), l.allow("k", now)
	if !first || !second || third {
		t.Fatal("the third call inside the window must be refused")
	}
	if !l.allow("other", now) {
		t.Fatal("limits are per key")
	}
	if !l.allow("k", now.Add(61*time.Second)) {
		t.Fatal("the window must slide")
	}
}

func heldAction(t *testing.T, m *MCPHandler, key *rbac.APIKeyPrincipal) string {
	t.Helper()
	w := httptest.NewRecorder()
	m.HandleMCP(w, mcpRequestAs(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mcptest.write","arguments":{}}}`, true, key, ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Held for approval") {
		t.Fatalf("not held: %d %s", w.Code, w.Body.String())
	}
	pending, err := m.h.svc.PendingMCPActions(context.Background(), "u1")
	if err != nil || len(pending) == 0 {
		t.Fatalf("no pending action (%v)", err)
	}
	return pending[0].ID
}

func TestMCPEnvironmentStaysInsideTheKeyFence(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	fenced := &rbac.APIKeyPrincipal{KeyID: "k1", EnvironmentIDs: []string{"envA"}}
	cases := []struct{ query, args, want string }{
		{"?env=envA", `{"env_id":"envB"}`, "names another environment"},
		{"", `{}`, "limited to some environments"},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		m.HandleMCP(w, mcpRequestAs(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mcptest.read","arguments":`+c.args+`}}`, true, fenced, c.query))
		if !strings.Contains(w.Body.String(), c.want) || !strings.Contains(w.Body.String(), `"isError":true`) {
			t.Fatalf("%s %s: want refusal %q, got %s", c.query, c.args, c.want, w.Body.String())
		}
	}
	if env, err := mcpEnv(MCPCaller{EnvID: "envA"}, json.RawMessage(`{"env_id":"envA"}`)); err != nil || env != "envA" {
		t.Fatalf("matching env must pass: %q %v", env, err)
	}
}

func TestMCPActionStatusIsPerKey(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	id := heldAction(t, m, &rbac.APIKeyPrincipal{KeyID: "k1"})
	w := httptest.NewRecorder()
	m.HandleMCP(w, mcpRequestAs(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"`+mcpActionStatusTool+`","arguments":{"id":"`+id+`"}}}`, true, &rbac.APIKeyPrincipal{KeyID: "k2"}, ""))
	if !strings.Contains(w.Body.String(), "no such action") {
		t.Fatalf("another key of the same user must not read the action: %s", w.Body.String())
	}
}

func TestMCPConcurrentApprovalsRunOnce(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	id := heldAction(t, m, &rbac.APIKeyPrincipal{KeyID: "k1"})
	before := mcpWrites.Load()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.HandleApproveMCPAction(httptest.NewRecorder(), decideReq(id, false))
		}()
	}
	wg.Wait()
	if got := mcpWrites.Load() - before; got != 1 {
		t.Fatalf("eight concurrent approvals ran the action %d times", got)
	}
}

func TestMCPApprovalRefusedOnceTheKeyIsRevoked(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	id := heldAction(t, m, &rbac.APIKeyPrincipal{KeyID: "k1"})
	if _, err := m.h.app.DB.Exec(`UPDATE api_keys SET is_active = 0 WHERE id = 'k1'`); err != nil {
		t.Fatal(err)
	}
	before := mcpWrites.Load()
	w := httptest.NewRecorder()
	m.HandleApproveMCPAction(w, decideReq(id, false))
	if w.Code != http.StatusForbidden || mcpWrites.Load() != before {
		t.Fatalf("a revoked key's action must not run: %d", w.Code)
	}
}

func TestMCPRejectsNonScalarIDs(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	resp := callMCP(t, m, `{"jsonrpc":"2.0","id":{"a":1},"method":"ping"}`)
	if resp.Error == nil || resp.Error.Code != rpcInvalidRequest {
		t.Fatalf("an object id must be refused, got %+v", resp)
	}
}

// TestMCPDecisionIsOneConditionalUpdate pins the guard the concurrent test relies
// on: a second move out of pending must fail even when nothing re-reads the row.
func TestMCPDecisionIsOneConditionalUpdate(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	id := heldAction(t, m, &rbac.APIKeyPrincipal{KeyID: "k1"})
	if err := m.h.svc.transitionAction(context.Background(), id, ActionPending, ActionApproved); err != nil {
		t.Fatal(err)
	}
	if err := m.h.svc.transitionAction(context.Background(), id, ActionPending, ActionApproved); !errors.Is(err, ErrMCPActionNotWaiting) {
		t.Fatalf("a second decision must be refused, got %v", err)
	}
}

func withBody(r *http.Request, method, body string) *http.Request {
	out := httptest.NewRequest(method, r.URL.String(), strings.NewReader(body))
	return out.WithContext(r.Context())
}

// TestMCPConsentRoutesRefuseAPIKeysAndAcceptSessions pins the consent boundary the
// CLI cannot cross: every API key is refused on the switch and the held-action
// routes, while a session passes and reading the switch stays open to a key.
func TestMCPConsentRoutesRefuseAPIKeysAndAcceptSessions(t *testing.T) {
	m := mcpFixture(t)
	if err := m.h.svc.SetMCPEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	before := mcpWrites.Load()
	id := heldAction(t, m, &rbac.APIKeyPrincipal{KeyID: "k1"})

	refused := []struct {
		name string
		call func(http.ResponseWriter)
	}{
		{"switch off", func(w http.ResponseWriter) {
			m.HandlePutMCPSettings(w, withBody(mcpRequest("", true), http.MethodPut, `{"enabled":false}`))
		}},
		{"list", func(w http.ResponseWriter) { m.HandleListMCPActions(w, mcpRequest("", true)) }},
		{"approve", func(w http.ResponseWriter) { m.HandleApproveMCPAction(w, decideReq(id, true)) }},
		{"deny", func(w http.ResponseWriter) { m.HandleDenyMCPAction(w, decideReq(id, true)) }},
	}
	for _, tc := range refused {
		w := httptest.NewRecorder()
		tc.call(w)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"err.mcp.session_required"`) {
			t.Fatalf("%s with an API key: want 403 err.mcp.session_required, got %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	if on, err := m.h.svc.IsMCPEnabled(context.Background()); err != nil || !on {
		t.Fatalf("a refused key must not switch the endpoint off (on=%v, %v)", on, err)
	}
	if pending, err := m.h.svc.PendingMCPActions(context.Background(), "u1"); err != nil || len(pending) != 1 || mcpWrites.Load() != before {
		t.Fatalf("a refused key must not decide or run the held action (%d pending, %v)", len(pending), err)
	}

	w := httptest.NewRecorder()
	m.HandleGetMCPSettings(w, mcpRequest("", true))
	if w.Code != http.StatusOK {
		t.Fatalf("reading the switch with a key must work (mcharbor mcp status): %d", w.Code)
	}
	w = httptest.NewRecorder()
	m.HandleListMCPActions(w, mcpRequest("", false))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), id) {
		t.Fatalf("a session must list its held actions: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	m.HandleDenyMCPAction(w, decideReq(id, false))
	if w.Code != http.StatusOK {
		t.Fatalf("a session must be able to deny: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	m.HandlePutMCPSettings(w, withBody(mcpRequest("", false), http.MethodPut, `{"enabled":false}`))
	if on, err := m.h.svc.IsMCPEnabled(context.Background()); w.Code != http.StatusOK || err != nil || on {
		t.Fatalf("a session must switch the endpoint off: %d on=%v %v", w.Code, on, err)
	}
}
