// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/pluginruntime"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// streamRow is one live route a browser opens over a WebSocket upgrade or a held-open
// request. deny lists the keys that each close it on their own: more than one means the
// check is any-of, where a deny on any listed key refuses although another is held.
type streamRow struct {
	name string
	path string
	deny []string
	ws   bool
}

// streamRows holds the stream and terminal routes the plain request sweep cannot see: the
// terminal decides in its handler, and a WebSocket handshake answers the refusal itself
// rather than upgrading. The allowed answer is whatever the handler says past the check
// (a missing container, no daemon), never 403.
var streamRows = []streamRow{
	{name: "terminal shell (any-of)", path: "/api/terminal/ws?env=" + denyEnv, deny: []string{"terminal.access", "containers.manage"}, ws: true},
	{name: "terminal debug shell", path: "/api/terminal/ws?env=" + denyEnv + "&debugSession=deny-dbg", deny: []string{"containers.debug_shell"}, ws: true},
	{name: "host terminal", path: "/api/system/host-terminal/ws?env=" + denyEnv, deny: []string{"terminal.access"}, ws: true},
	{name: "container logs (SSE)", path: "/api/logs/deny-x?env=" + denyEnv + "&follow=true", deny: []string{"logs.view"}},
	{name: "stored logs", path: "/api/logs/stored?env=" + denyEnv, deny: []string{"logs.view"}},
	{name: "event stream (SSE)", path: "/api/events/stream?env=" + denyEnv, deny: []string{"events.view"}},
}

// streamStatus opens the route through a real listener, the way a browser does, and returns
// the HTTP status the handshake or the response head carries.
func (f *denyFixture) streamStatus(base string, row streamRow) (int, string) {
	f.t.Helper()
	header := http.Header{}
	header.Set("Cookie", auth.SessionCookie+"="+f.session)
	header.Set("Origin", base)
	if row.ws {
		d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
		conn, resp, err := d.Dial("ws"+strings.TrimPrefix(base, "http")+row.path, header)
		if err == nil {
			if cerr := conn.Close(); cerr != nil {
				f.t.Logf("closing the websocket: %v", cerr)
			}
			return http.StatusSwitchingProtocols, ""
		}
		if resp == nil {
			f.t.Fatalf("%s: dialing failed with no response: %v", row.name, err)
		}
		defer func() {
			if cerr := resp.Body.Close(); cerr != nil {
				f.t.Logf("closing the handshake body: %v", cerr)
			}
		}()
		head, err := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if err != nil {
			f.t.Logf("reading the handshake body: %v", err)
		}
		return resp.StatusCode, string(head)
	}
	req, err := http.NewRequest(http.MethodGet, base+row.path, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header = header
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		f.t.Fatalf("%s: %v", row.name, err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			f.t.Logf("closing the response body: %v", cerr)
		}
	}()
	head, err := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if err != nil {
		f.t.Logf("reading the response head: %v", err)
	}
	return resp.StatusCode, string(head)
}

// runDenyStreams serves the booted host on a real listener and opens each stream row: a
// deny on any listed key refuses the handshake (or the stream head) with the permission
// layer's 403, break-glass sets it aside, and with no deny the route is not refused.
func runDenyStreams(t *testing.T, f *denyFixture) {
	defer f.as(t)()
	srv := httptest.NewServer(f.root)
	t.Cleanup(srv.Close)
	for _, row := range streamRows {
		t.Run(row.name, func(t *testing.T) {
			f.t = t
			f.clearDenies()
			f.closeBreakGlass()
			if code, body := f.streamStatus(srv.URL, row); denyDenied(code, body) {
				t.Fatalf("%s refused with no deny in place: %d %s", row.path, code, body)
			}
			for i, key := range row.deny {
				f.clearDenies()
				f.denyKey(fmt.Sprintf("stream-%d", i), key, "", "", "")
				if code, body := f.streamStatus(srv.URL, row); !denyDenied(code, body) {
					t.Errorf("%s with a deny on %s (any of %v, the others held) was not refused: %d %s", row.path, key, row.deny, code, body)
				}
				f.openBreakGlass()
				if code, body := f.streamStatus(srv.URL, row); denyDenied(code, body) {
					t.Errorf("%s: break-glass did not set the deny on %s aside: %d %s", row.path, key, code, body)
				}
				f.closeBreakGlass()
			}
			f.clearDenies()
		})
	}
}

// runDenyPluginRoutes registers a fake plugin route in the live routing table the way the
// loader does, gated by the host's own plugin gate, and calls it through the booted host.
func runDenyPluginRoutes(t *testing.T, f *denyFixture) {
	defer f.as(t)()
	const key, pattern = "containers.manage", "/denyplugin/ping"
	deps := &pluginRouterDeps{app: f.p.app, rbac: f.p.app.RBACService}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	deps.SetPluginRoutes("addon-denyplugin", []pluginruntime.Route{{
		Method: http.MethodGet, Pattern: pattern, AuthClass: router.PluginAuthProtected, Permission: key,
		Handler: deps.PluginPermissionMiddleware(key, "/api"+pattern)(ok),
	}})
	t.Cleanup(func() { deps.SetPluginRoutes("addon-denyplugin", nil) })
	path := "/api" + pattern

	if code, body := f.call(http.MethodGet, path, ""); code != http.StatusNoContent {
		t.Fatalf("the plugin route with no deny: %d %s, want 204", code, body)
	}
	f.denyKey("plug-1", key, "", "", "")
	if code, body := f.call(http.MethodGet, path, ""); code != http.StatusForbidden {
		t.Fatalf("a user denied %s still reached the plugin route: %d %s", key, code, body)
	}
	f.openBreakGlass()
	if code, body := f.call(http.MethodGet, path, ""); code != http.StatusNoContent {
		t.Errorf("break-glass did not set the deny aside on the plugin route: %d %s", code, body)
	}
	f.closeBreakGlass()
	f.clearDenies()

	f.exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, granted_by)
		VALUES ('plug-env', 'deny-op', '` + key + `', 'deny', '` + denyEnv + `', 'admin')`)
	if code, body := f.call(http.MethodGet, path+"?env="+denyEnv, ""); code != http.StatusForbidden {
		t.Errorf("an environment-scoped deny did not close the plugin route in that environment: %d %s", code, body)
	}
	if code, body := f.call(http.MethodGet, path+"?env=env-elsewhere", ""); code != http.StatusNoContent {
		t.Errorf("an environment-scoped deny closed the plugin route in another environment: %d %s", code, body)
	}
}
