// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// denyEnv is the environment the rows act in: a socket environment whose socket does not exist,
// so nothing waits on a daemon, and whose path is the marker the connection-details row looks for.
const (
	denyAgentEnv   = "env-deny-agent"
	denyEnv        = "env-deny-routes"
	denySocketPath = "/nonexistent/deny-routes-marker.sock"
)

// denyRoute is one module's representative check. The caller holds every key through a wildcard
// role; deny names the per-user deny overrides that must take the check away. refused reads the
// response: most checks answer 403, a filtered read leaves something out instead.
type denyRoute struct {
	module  string
	deny    []string
	method  string
	path    string
	body    func(f *denyFixture) string
	refused func(code int, body string) bool
}

func forbidden(code int, _ string) bool { return code == http.StatusForbidden }

func lacks(marker string) func(int, string) bool {
	return func(code int, body string) bool { return code == http.StatusOK && !strings.Contains(body, marker) }
}

// denyRoutes holds one row per module whose user-facing check reads per-user denies. The key
// denied is the one the module checks itself (in the handler or service) wherever it differs from
// the route gate's, so a module that goes back to a role-only check fails its row.
var denyRoutes = []denyRoute{
	{module: "environments", deny: []string{"environments.manage"}, method: http.MethodGet,
		path: "/api/environments/" + denyEnv, refused: lacks(denySocketPath)},
	{module: "dashboard", deny: []string{"stacks.view"}, method: http.MethodGet,
		path: "/api/dashboard/summary", refused: lacks(`"stacks"`)},
	{module: "maintenance", deny: []string{"environments.view"}, method: http.MethodGet,
		path: "/api/maintenance", refused: lacks(denyEnv)},
	{module: "scans", deny: []string{"scans.view"}, method: http.MethodPost,
		path: "/api/scans/digests", body: fixed(`{"name":"deny-digest","cron":"0 7 * * 1","severityFloor":"high"}`), refused: forbidden},
	{module: "users", deny: []string{"account.password.reset"}, method: http.MethodPut,
		path: "/api/users/deny-victim/password", body: fixed(`{"newPassword":"Correct-Horse-Battery-9"}`), refused: forbidden},
	{module: "workflows", deny: []string{"alerts.manage"}, method: http.MethodPut,
		path: "/api/workflows/deny-wf", body: fixed(`{"canvasData":"{\"nodes\":[{\"id\":\"n1\",\"action\":\"itsm-open\"}],\"edges\":[]}"}`), refused: forbidden},
	{module: "updates", deny: []string{"system.manage"}, method: http.MethodPut,
		path: "/api/updates/settings", body: fixed(`{"autoInstall":true,"enabled":false}`), refused: forbidden},
	{module: "approvals", deny: []string{"approvals.view", "approvals.decide"}, method: http.MethodGet,
		path: "/api/approvals/deny-approval", refused: forbidden},
	{module: "api_keys", deny: []string{"api_keys.view"}, method: http.MethodGet,
		path: "/api/api-keys", refused: forbidden},
	{module: "stacks (env reveal)", deny: []string{"stacks.manage"}, method: http.MethodGet,
		path: "/api/stacks/denyweb/env-vars?env=" + denyEnv + "&reveal=true", refused: forbidden},
	{module: "stacks (list)", deny: []string{"stacks.view@stack:denyweb"}, method: http.MethodGet,
		path: "/api/stacks?env=" + denyEnv, refused: lacks(`"denyweb"`)},
	{module: "agents (list)", deny: []string{"environments.view"}, method: http.MethodGet,
		path: "/api/agents", refused: lacks(denyAgentEnv)},
	{module: "docker info", deny: []string{"environments.view", "containers.view"}, method: http.MethodGet,
		path: "/api/docker/info?env=" + denyEnv, refused: forbidden},
	{module: "registry (vault link)", deny: []string{"secrets.use"}, method: http.MethodPost,
		path: "/api/registries", body: func(f *denyFixture) string {
			return `{"name":"deny-registry","url":"registry.deny.test","username":"u","passwordSecretId":"` + f.secretID + `"}`
		}, refused: forbidden},
	{module: "git (vault link)", deny: []string{"secrets.use"}, method: http.MethodPost,
		path: "/api/git", body: func(f *denyFixture) string {
			return `{"name":"deny-git","url":"https://git.deny.test/r.git","branch":"main","authType":"token","credentialRefSecretId":"` + f.secretID + `"}`
		}, refused: forbidden},
	{module: "secrets (stack usage)", deny: []string{"stacks.view@stack:denyweb"}, method: http.MethodGet,
		path: "/api/secrets/usage?resourceType=stack&resourceId=denyweb&env=" + denyEnv, refused: forbidden},
}

func fixed(s string) func(*denyFixture) string { return func(*denyFixture) string { return s } }

type denyFixture struct {
	t        *testing.T
	root     chi.Router
	p        *platform
	session  string
	secretID string
}

// bootDenyFixture boots the real host in-process on an empty data directory, the way run does,
// and signs in a user who holds every key through a wildcard role.
func bootDenyFixture(t *testing.T) *denyFixture {
	t.Helper()
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("LOG_LEVEL", "error")
	p, err := newPlatform()
	t.Cleanup(p.close)
	if err != nil {
		t.Fatalf("building the platform: %v", err)
	}
	host := module.NewHost(module.WithBus(p.bus), module.WithLogger(p.logger))
	mods, err := module.Registered()
	if err == nil {
		err = host.Add(mods...)
	}
	if err == nil {
		err = p.supply(host)
	}
	if err == nil {
		err = host.Boot(context.Background())
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), docker.CallTimeout)
		defer cancel()
		if err := host.Stop(ctx); err != nil {
			t.Logf("stopping the modules: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("booting the modules: %v", err)
	}
	f := &denyFixture{t: t, root: router.New(p.app), p: p}
	f.exec(
		`INSERT INTO users (id, username, password_hash, is_active) VALUES ('deny-op', 'deny-op', 'x', 1)`,
		`INSERT INTO users (id, username, password_hash, is_active) VALUES ('deny-victim', 'deny-victim', 'x', 1)`,
		`INSERT INTO roles (id, name, permissions) VALUES ('deny-all', 'deny-all', '["*"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('deny-ur', 'deny-op', 'deny-all', NULL)`,
		`INSERT INTO environments (id, name, connection_type, socket_path) VALUES ('`+denyEnv+`', 'deny routes', 'socket', '`+denySocketPath+`')`,
		`INSERT INTO environments (id, name, connection_type) VALUES ('`+denyAgentEnv+`', 'deny agent', 'agent')`,
		`INSERT INTO maintenance_state (environment_id, reason) VALUES ('`+denyEnv+`', 'deny routes')`,
		`INSERT INTO workflows (id, name, created_at, updated_at) VALUES ('deny-wf', 'deny wf', '2026-12-20T00:00:00Z', '2026-12-20T00:00:00Z')`,
		`INSERT INTO approval_requests (id, category, requester_id, method, path, expires_at)
			VALUES ('deny-approval', 'stack.remove', 'deny-victim', 'DELETE', '/api/stacks/x', '2099-01-01T00:00:00Z')`,
		`INSERT INTO stacks (id, name, environment_id, project_path, compose_file, status, created_at, updated_at)
			VALUES ('deny-stack', 'denyweb', '`+denyEnv+`', '/nonexistent/denyweb', 'docker-compose.yml', 'unknown', '2026-12-20T00:00:00Z', '2026-12-20T00:00:00Z')`,
	)
	session, err := p.app.AuthService.CreateSession("deny-op")
	if err != nil {
		t.Fatalf("signing in: %v", err)
	}
	f.session = session
	code, body := f.call(http.MethodPost, "/api/secrets", `{"name":"DENY_ROUTES","scope":"global","value":"deny-routes-value"}`)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("creating the vault secret the link rows use: %d %s", code, body)
	}
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Data.ID == "" {
		t.Fatalf("reading the created secret %s: %v", body, err)
	}
	f.secretID = created.Data.ID
	return f
}

func (f *denyFixture) exec(queries ...string) {
	f.t.Helper()
	for _, q := range queries {
		if _, err := f.p.app.DB.Exec(q); err != nil {
			f.t.Fatalf("%s: %v", q, err)
		}
	}
}

func (f *denyFixture) call(method, path, body string) (int, string) {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: f.session})
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.root.ServeHTTP(rec, req)
	raw, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return rec.Code, string(raw)
}

// addDeny writes a per-user deny; "key@stack:name" scopes it to one stack in denyEnv.
func (f *denyFixture) addDeny(i int, spec string) {
	f.t.Helper()
	key, stack, scoped := strings.Cut(spec, "@stack:")
	if scoped {
		if _, err := f.p.app.DB.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, granted_by)
			VALUES (?, 'deny-op', ?, 'deny', ?, ?, 'admin')`, "deny-row-"+string(rune('a'+i)), key, denyEnv, stack); err != nil {
			f.t.Fatal(err)
		}
		return
	}
	if _, err := f.p.app.DB.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by)
		VALUES (?, 'deny-op', ?, 'deny', 'admin')`, "deny-row-"+string(rune('a'+i)), key); err != nil {
		f.t.Fatal(err)
	}
}

// TestModuleChecksHonourPerUserDenies is the behaviour behind TestNoNewDirectPermissionCallers:
// for each module that decides on a user's request with a deny-aware helper, a representative
// route of the fully booted host is called by a user who holds every key, once with a per-user
// deny on the key the module checks (refused) and once without it (not refused). The deny row
// runs first, so a route that changes state is refused before the allowed call changes it. The
// route-level phases in deny_sweep_test.go run on the same boot, which the process allows once.
func TestModuleChecksHonourPerUserDenies(t *testing.T) {
	if testing.Short() {
		t.Skip("boots the whole host")
	}
	f := bootDenyFixture(t)
	t.Run("representative module checks", func(t *testing.T) { runModuleRows(t, f) })
	runDenySweeps(t, f)
}

// runModuleRows runs each denyRoutes row against the booted host.
func runModuleRows(t *testing.T, f *denyFixture) {
	for _, row := range denyRoutes {
		t.Run(row.module, func(t *testing.T) {
			body := ""
			if row.body != nil {
				body = row.body(f)
			}
			for i, spec := range row.deny {
				f.addDeny(i, spec)
			}
			code, got := f.call(row.method, row.path, body)
			if !row.refused(code, got) {
				t.Errorf("%s %s with a deny on %v was not refused: %d %s", row.method, row.path, row.deny, code, got)
			}
			// F16: an open break-glass session sets the same deny aside, in the handler and service
			// checks as it does in the gates; the call that follows runs before the deny returns.
			f.openBreakGlass()
			code, got = f.call(row.method, row.path, body)
			if row.refused(code, got) {
				t.Errorf("%s %s with a deny on %v under break-glass was still refused: %d %s", row.method, row.path, row.deny, code, got)
			}
			f.closeBreakGlass()
			f.exec(`DELETE FROM user_permissions WHERE user_id = 'deny-op'`)
			code, got = f.call(row.method, row.path, body)
			if row.refused(code, got) {
				t.Errorf("%s %s without a deny was refused too, so the row proves nothing: %d %s", row.method, row.path, code, got)
			}
		})
	}
}
