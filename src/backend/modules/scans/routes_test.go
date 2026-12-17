// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type routeFixture struct {
	router http.Handler
	db     *sql.DB
}

func newRouteFixture(t *testing.T) *routeFixture {
	t.Helper()
	d := newDigestFixture(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('viewer', 'viewer', '["scans.view"]')`)
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('digester', 'digester', '["scans.view","scans.digests.manage"]')`)
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('keyonly', 'keyonly', '["scans.digests.manage"]')`)
	for _, u := range []string{"viewer-a", "digester-a", "digester-global", "nobody", "blind", "mixed"} {
		exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u)
	}
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', 'viewer-a', 'viewer', 'env-a')`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur2', 'digester-a', 'digester', 'env-a')`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur3', 'digester-global', 'digester', NULL)`)
	// blind holds the digest key globally and can read no scans; mixed holds it globally and reads scans on env-a only.
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur4', 'blind', 'keyonly', NULL)`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur5', 'mixed', 'keyonly', NULL)`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur6', 'mixed', 'viewer', 'env-a')`)
	d.seedFindings(t)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := &router.AppDeps{DB: d.db, Logger: logger, RBACService: rbac.NewService(d.db), AuditLog: audit.NewLogger(d.db, "")}
	registerRoutes(app, &Handler{app: app, service: d.svc, digests: NewDigestStore(d.db)})
	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	return &routeFixture{router: root, db: d.db}
}

func (f *routeFixture) call(user, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/scans"+target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *routeFixture) auditCount(t *testing.T, action string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE entity_type = 'scan_digest' AND action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func codeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not JSON: %s", rec.Body)
	}
	return env.Code
}

const digestBody = `{"name":"Weekly","enabled":true,"channels":["ch1"],"severityFloor":"high","includeNew":true,"includeTotals":true,"includeTopImages":true,"topN":5,"cron":"0 8 * * 1"}`

func TestSARIFRouteNeedsScansViewOnTheScansEnvironment(t *testing.T) {
	f := newRouteFixture(t)

	rec := f.call("viewer-a", http.MethodGet, "/new/sarif", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("scans.view in the scan's environment: HTTP %d %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/sarif+json" {
		t.Errorf("content type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.HasSuffix(cd, `.sarif"`) {
		t.Errorf("content disposition = %q, want a .sarif attachment", cd)
	}
	var doc struct {
		Version string `json:"version"`
		Runs    []struct {
			Results []struct{ RuleID string } `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Version != "2.1.0" || len(doc.Runs) != 1 || len(doc.Runs[0].Results) != 3 {
		t.Fatalf("the download is not the scan's SARIF: %v %s", err, rec.Body)
	}

	if rec := f.call("viewer-a", http.MethodGet, "/other/sarif", ""); rec.Code != http.StatusForbidden {
		t.Errorf("a scan of another environment: HTTP %d, want 403", rec.Code)
	}
	if rec := f.call("nobody", http.MethodGet, "/new/sarif", ""); rec.Code != http.StatusForbidden {
		t.Errorf("a user without scans.view: HTTP %d, want 403", rec.Code)
	}
}

func TestFixableQueryIsValidatedAndApplied(t *testing.T) {
	f := newRouteFixture(t)
	if rec := f.call("viewer-a", http.MethodGet, "/new/vulnerabilities?fixable=maybe", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("fixable=maybe: HTTP %d, want 400", rec.Code)
	}
	rec := f.call("viewer-a", http.MethodGet, "/new/vulnerabilities?fixable=true", "")
	var page struct {
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d %s", rec.Code, rec.Body)
	}
	if rec.Body.String() == "" || !strings.Contains(rec.Body.String(), "CVE-OLD") || strings.Contains(rec.Body.String(), "CVE-NEW") {
		t.Errorf("fixable=true must keep CVE-OLD and drop the unfixable CVE-NEW: %s", rec.Body)
	}
}

func TestDigestRoutesAreGatedByTheGlobalDigestsKey(t *testing.T) {
	f := newRouteFixture(t)

	// A digest reveals environments and channels across the install: reading it takes the manage key, not scans.view.
	for _, who := range []string{"viewer-a", "digester-a", "nobody"} {
		if rec := f.call(who, http.MethodGet, "/digests?env=env-a", ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s listing digests: HTTP %d, want 403", who, rec.Code)
		}
	}
	if rec := f.call("digester-global", http.MethodGet, "/digests", ""); rec.Code != http.StatusOK {
		t.Errorf("listing with the global key: HTTP %d %s", rec.Code, rec.Body)
	}
	for _, who := range []string{"viewer-a", "digester-a", "nobody"} {
		// With ?env= given, scans.view in env-a passes a plain RequirePermission; the key must still be refused.
		if rec := f.call(who, http.MethodPost, "/digests?env=env-a", digestBody); rec.Code != http.StatusForbidden {
			t.Errorf("%s creating a digest: HTTP %d, want 403 (scans.digests.manage is global)", who, rec.Code)
		}
	}
	if n := f.auditCount(t, "create"); n != 0 {
		t.Fatalf("a refused request was audited as a create (%d)", n)
	}

	rec := f.call("digester-global", http.MethodPost, "/digests", digestBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a global digests.manage holder: HTTP %d %s", rec.Code, rec.Body)
	}
	var created struct {
		Data Digest `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Data.ID == "" {
		t.Fatalf("no digest came back: %v %s", err, rec.Body)
	}
	id := created.Data.ID

	for _, c := range []struct{ user, method string }{{"viewer-a", http.MethodPut}, {"viewer-a", http.MethodDelete}, {"digester-a", http.MethodDelete}} {
		if rec := f.call(c.user, c.method, "/digests/"+id, digestBody); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: HTTP %d, want 403", c.user, c.method, rec.Code)
		}
	}
	if rec := f.call("digester-global", http.MethodPut, "/digests/"+id, strings.Replace(digestBody, "Weekly", "Renamed", 1)); rec.Code != http.StatusOK {
		t.Fatalf("update: HTTP %d %s", rec.Code, rec.Body)
	}
	if rec := f.call("digester-global", http.MethodDelete, "/digests/"+id, ""); rec.Code != http.StatusOK {
		t.Fatalf("delete: HTTP %d %s", rec.Code, rec.Body)
	}
	if rec := f.call("digester-global", http.MethodDelete, "/digests/"+id, ""); rec.Code != http.StatusNotFound {
		t.Errorf("deleting twice: HTTP %d, want 404", rec.Code)
	}
	for _, action := range []string{"create", "update", "delete"} {
		if n := f.auditCount(t, action); n != 1 {
			t.Errorf("audit rows for %s = %d, want 1", action, n)
		}
	}
}

func TestDigestChannelPickerNeedsTheKeyAndShowsNoConfig(t *testing.T) {
	f := newRouteFixture(t)
	if _, err := f.db.Exec(`INSERT INTO communication_channels (id, name, channel_type, enabled, config_enc, created_at, updated_at) VALUES ('off', 'Off', 'ntfy', 0, 'secret', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"viewer-a", "digester-a", "nobody"} {
		if rec := f.call(who, http.MethodGet, "/digests/channels?env=env-a", ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s reading the channel picker: HTTP %d, want 403", who, rec.Code)
		}
	}
	rec := f.call("blind", http.MethodGet, "/digests/channels", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("with the key: HTTP %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 3 {
		t.Fatalf("channels = %v, want the three enabled ones and not the disabled one", out.Data)
	}
	for _, c := range out.Data {
		if len(c) != 3 || c["id"] == nil || c["name"] == nil || c["type"] == nil {
			t.Errorf("a channel entry must be exactly id, name and type: %v", c)
		}
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("channel config leaked: %s", rec.Body)
	}
}

func TestDigestNeedsScansViewOnEveryEnvironmentItCovers(t *testing.T) {
	f := newRouteFixture(t)
	withEnvs := func(envs string) string {
		return strings.Replace(digestBody, `"enabled":true`, `"enabled":true,"environments":`+envs, 1)
	}
	cases := []struct {
		user, body string
		want       int
	}{
		{"blind", digestBody, http.StatusForbidden},                    // all environments, no global scans.view
		{"blind", withEnvs(`["env-a"]`), http.StatusForbidden},         // the key alone does not read env-a
		{"mixed", digestBody, http.StatusForbidden},                    // scans.view on env-a is not global
		{"mixed", withEnvs(`["env-a","env-b"]`), http.StatusForbidden}, // one environment out of reach is enough
		{"mixed", withEnvs(`["env-a"]`), http.StatusCreated},
		{"digester-global", digestBody, http.StatusCreated},
	}
	for _, c := range cases {
		rec := f.call(c.user, http.MethodPost, "/digests", c.body)
		if rec.Code != c.want {
			t.Errorf("%s with %s: HTTP %d %s, want %d", c.user, c.body[len(c.body)-60:], rec.Code, rec.Body, c.want)
		}
		if c.want == http.StatusForbidden && codeOf(t, rec) != "err.scan_digest.scope_forbidden" {
			t.Errorf("%s: code %q, want err.scan_digest.scope_forbidden", c.user, codeOf(t, rec))
		}
	}
	// The same rule holds when an existing digest is edited.
	created := f.call("digester-global", http.MethodPost, "/digests", withEnvs(`["env-a"]`))
	var out struct {
		Data Digest `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if rec := f.call("mixed", http.MethodPut, "/digests/"+out.Data.ID, withEnvs(`["env-b"]`)); rec.Code != http.StatusForbidden {
		t.Errorf("widening a digest to an unreadable environment: HTTP %d, want 403", rec.Code)
	}
}

func TestDigestRoutesAnswerValidationWithI18nCodes(t *testing.T) {
	f := newRouteFixture(t)
	cases := []struct{ name, body, code string }{
		{"bad cron", strings.Replace(digestBody, "0 8 * * 1", "soon", 1), "err.scan_digest.cron_invalid"},
		{"under the 15 minute floor", strings.Replace(digestBody, "0 8 * * 1", "*/5 * * * *", 1), "err.scan_digest.interval_too_short"},
		{"no channel", strings.Replace(digestBody, `["ch1"]`, `[]`, 1), "err.scan_digest.channel_required"},
		{"unknown channel", strings.Replace(digestBody, `["ch1"]`, `["zzz"]`, 1), "err.scan_digest.channel_unknown"},
		{"no name", strings.Replace(digestBody, "Weekly", "", 1), "err.scan_digest.name_required"},
	}
	for _, c := range cases {
		rec := f.call("digester-global", http.MethodPost, "/digests", c.body)
		if rec.Code != http.StatusBadRequest || codeOf(t, rec) != c.code {
			t.Errorf("%s: HTTP %d code %q, want 400 %q", c.name, rec.Code, codeOf(t, rec), c.code)
		}
	}
	if list := listDigests(t, NewDigestStore(f.db)); len(list) != 0 {
		t.Errorf("a refused save stored %d digests", len(list))
	}
}

func TestDigestMigrationGrantsTheKeyToEveryHolderOfScansManage(t *testing.T) {
	database := migratedScansDB(t)
	// The migration already ran on a fresh database; re-run it over rows that look like an upgrade.
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('mgr', 'mgr', '["scans.view","scans.manage"]')`)
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('ro', 'ro', '["scans.view"]')`)
	sqlText, err := migrationFiles.ReadFile("migrations/002_digest_permission_roles.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(sqlText))

	has := func(table, id string) bool {
		var perms string
		if err := database.QueryRow(`SELECT permissions FROM `+table+` WHERE `+map[string]string{"roles": "id", "role_presets": "key"}[table]+` = ?`, id).Scan(&perms); err != nil { // SQL identifier: table is a test constant
			t.Fatal(err)
		}
		return strings.Contains(perms, "scans.digests.manage")
	}
	if !has("roles", "mgr") {
		t.Error("a role holding scans.manage did not get scans.digests.manage")
	}
	if has("roles", "ro") {
		t.Error("a read-only role was given scans.digests.manage")
	}
	rows, err := database.Query(`SELECT key, permissions FROM role_presets LIMIT 1000`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // test teardown
	sawManager := false
	for rows.Next() {
		var key, perms string
		if err := rows.Scan(&key, &perms); err != nil {
			t.Fatal(err)
		}
		holdsManage := strings.Contains(perms, `"scans.manage"`)
		holdsDigest := strings.Contains(perms, `"scans.digests.manage"`)
		sawManager = sawManager || holdsManage
		if holdsManage != holdsDigest {
			t.Errorf("preset %s: scans.manage=%v but scans.digests.manage=%v", key, holdsManage, holdsDigest)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !sawManager {
		t.Fatal("no preset holds scans.manage; the test proves nothing")
	}
}
