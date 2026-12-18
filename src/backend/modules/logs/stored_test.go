// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

var testFilters = []plugincaps.LogStoreFilter{{Key: "container", LabelKey: "f.c"}, {Key: "stack", LabelKey: "f.s"}}

func testStore() plugincaps.Capability {
	return plugincaps.Capability{
		Plugin: "logging-demo", Kind: plugincaps.KindLogStore, LabelNS: "demo",
		Routes:           map[string]string{"query": "/api/demo/query", "labels": "/api/demo/labels", "manifest": "/api/demo/manifest"},
		Filters:          testFilters,
		RoutePermissions: map[string]string{"query": "demo.query", "labels": "demo.query", "manifest": "demo.manage"},
	}
}

func testApplier() plugincaps.Capability {
	return plugincaps.Capability{
		Plugin: "addon-demo", Kind: plugincaps.KindKubernetesApply,
		Routes:           map[string]string{"apply": "/api/kdemo/apply", "targets": "/api/kdemo/clusters"},
		RoutePermissions: map[string]string{"apply": "kdemo.apply", "targets": "kdemo.view"},
	}
}

// fakePlugins is the plugin router as the host mounts it: it sees the route path and the
// requester on the context, and records what it was asked.
type fakePlugins struct {
	mu       sync.Mutex
	calls    []string
	envs     []string
	users    []string
	bodies   []string
	deny     bool
	manifest string
}

func (f *fakePlugins) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	f.envs = append(f.envs, r.URL.Query().Get("env"))
	f.bodies = append(f.bodies, string(body))
	if u := auth.UserFromContext(r.Context()); u != nil {
		f.users = append(f.users, u.ID)
	}
	w.Header().Set("Content-Type", "application/json")
	answer := `{"success":false}`
	switch {
	case f.deny:
		w.WriteHeader(http.StatusForbidden)
		answer = `{"success":false,"code":"loki.denied","error":"denied"}`
	case r.URL.Path == "/api/demo/query":
		answer = `{"success":true,"data":{"lines":[
			{"ts":"2026-12-01T10:00:00Z","line":"older","labels":{"container":"web","secret_label":"x"}},
			{"ts":"2026-12-01T11:00:00Z","line":"newer","labels":{"container":"web"}}],"nextCursor":"c1","shared":true}}`
	case r.URL.Path == "/api/demo/labels":
		answer = `{"success":true,"data":{"labels":{"container":["web"],"pod":["p"]}}}`
	case r.URL.Path == "/api/demo/manifest":
		answer = `{"success":true,"data":{"manifest":` + f.manifest + `,"target":"cluster-1"}}`
	case r.URL.Path == "/api/kdemo/apply":
		answer = `{"success":true}`
	case r.URL.Path == "/api/kdemo/clusters":
		answer = `{"success":true,"data":[{"id":"cluster-1","name":"prod","kubeconfig":"never"}]}`
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	if _, err := io.WriteString(w, answer); err != nil {
		return
	}
}

// newStoredRouter mounts the four stored routes behind the real RBAC middleware: opsA holds
// logs.view on envAAA only.
func newStoredRouter(t *testing.T, store, applier func() (plugincaps.Capability, bool)) (chi.Router, *fakePlugins) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "logs_stored_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO environments (id, name) VALUES ('envAAA', 'A'), ('envBBB', 'B')`,
		`INSERT INTO plugin_permissions (origin, permission_key, scope) VALUES
			('logging-demo', 'demo.query', 'env'), ('logging-demo', 'demo.manage', 'env'),
			('addon-demo', 'kdemo.apply', 'env'), ('addon-demo', 'kdemo.view', 'env')`,
		`INSERT INTO users (id, username, password_hash) VALUES ('opsA', 'opsA', 'x'), ('nobody', 'nobody', 'x'), ('viewer', 'viewer', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-logs', 'r-logs', '["logs.view","demo.query","demo.manage","kdemo.apply","kdemo.view"]'), ('r-view', 'r-view', '["logs.view"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', 'opsA', 'r-logs', 'envAAA'), ('ur2', 'viewer', 'r-view', 'envAAA')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	rbacSvc := rbac.NewService(database)
	plugins := &fakePlugins{manifest: `"apiVersion: v1\nkind: Namespace\n"`}
	h := &Handler{
		app: &router.AppDeps{
			Config: &config.Config{}, RBACService: rbacSvc, AuditLog: audit.NewLogger(database, ""),
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
		stored: &storedService{plugins: plugins, store: store, applier: applier, perms: rbacSvc},
	}
	r := chi.NewRouter()
	view := rbac.RequirePermission(rbacSvc, rbac.PermLogsView)
	r.With(view).Get("/logs/stored", h.HandleStored)
	r.With(view).Get("/logs/stored/labels", h.HandleStoredLabels)
	r.With(view).Get("/logs/stored/shipper/targets", h.HandleShipperTargets)
	r.With(view).Post("/logs/stored/shipper/apply", h.HandleShipperApply)
	return r, plugins
}

func present(c plugincaps.Capability) func() (plugincaps.Capability, bool) {
	return func() (plugincaps.Capability, bool) { return c, true }
}

func absent() (plugincaps.Capability, bool) { return plugincaps.Capability{}, false }

func serve(r chi.Router, userID, method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: userID, Username: userID}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func envelopeCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unreadable envelope %q: %v", rec.Body.String(), err)
	}
	return body.Code
}

// TestStoredRoutesWithoutAStoreAreACodedNotFound: no log-store capability is a valid state, and
// every stored route says so with a code rather than a generic 404.
func TestStoredRoutesWithoutAStoreAreACodedNotFound(t *testing.T) {
	r, plugins := newStoredRouter(t, absent, absent)
	for _, target := range []string{"/logs/stored?env=envAAA", "/logs/stored/labels?env=envAAA"} {
		rec := serve(r, "opsA", http.MethodGet, target)
		if rec.Code != http.StatusNotFound || envelopeCode(t, rec) != string(ErrLogsStoreMissing) {
			t.Fatalf("%s with no store: HTTP %d %s", target, rec.Code, rec.Body.String())
		}
	}
	rec := serve(r, "opsA", http.MethodPost, "/logs/stored/shipper/apply?env=envAAA")
	if rec.Code != http.StatusNotFound || envelopeCode(t, rec) != string(ErrLogsStoreMissing) {
		t.Fatalf("apply with no store: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if len(plugins.calls) != 0 {
		t.Fatalf("no plugin may be called without a store: %v", plugins.calls)
	}
}

// TestStoredRoutesNeedLogsView: a user without logs.view is refused before any plugin is asked.
func TestStoredRoutesNeedLogsView(t *testing.T) {
	r, plugins := newStoredRouter(t, present(testStore()), present(testApplier()))
	for _, c := range []struct{ method, target string }{
		{http.MethodGet, "/logs/stored?env=envAAA"},
		{http.MethodGet, "/logs/stored/labels?env=envAAA"},
		{http.MethodGet, "/logs/stored/shipper/targets?env=envAAA"},
		{http.MethodPost, "/logs/stored/shipper/apply?env=envAAA"},
	} {
		if rec := serve(r, "nobody", c.method, c.target); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s without logs.view: HTTP %d, want 403", c.method, c.target, rec.Code)
		}
	}
	if len(plugins.calls) != 0 {
		t.Fatalf("a refused request reached the plugin: %v", plugins.calls)
	}
}

// TestStoredRoutesNeedThePluginsOwnKeys: logs.view alone reaches no plugin route; the host
// checks the key each capability route requires (resolved from the manifest) first.
func TestStoredRoutesNeedThePluginsOwnKeys(t *testing.T) {
	r, plugins := newStoredRouter(t, present(testStore()), present(testApplier()))
	for _, c := range []struct{ method, target string }{
		{http.MethodGet, "/logs/stored?env=envAAA"},
		{http.MethodGet, "/logs/stored/labels?env=envAAA"},
		{http.MethodGet, "/logs/stored/shipper/targets?env=envAAA"},
		{http.MethodPost, "/logs/stored/shipper/apply?env=envAAA"},
	} {
		rec := serve(r, "viewer", c.method, c.target)
		if rec.Code != http.StatusForbidden || envelopeCode(t, rec) != string(ErrLogsStoredDenied) {
			t.Errorf("%s %s with logs.view only: HTTP %d %s", c.method, c.target, rec.Code, rec.Body.String())
		}
	}
	if len(plugins.calls) != 0 {
		t.Fatalf("a request without the plugin's key reached it: %v", plugins.calls)
	}
}

// TestStoredQueryIsPinnedToTheCheckedEnvironment: a grant on envAAA does not read envBBB, and the
// call the store receives carries exactly the environment RBAC checked and the requester.
func TestStoredQueryIsPinnedToTheCheckedEnvironment(t *testing.T) {
	r, plugins := newStoredRouter(t, present(testStore()), absent)
	if rec := serve(r, "opsA", http.MethodGet, "/logs/stored?env=envBBB"); rec.Code != http.StatusForbidden {
		t.Fatalf("query for envBBB with a grant on envAAA: HTTP %d, want 403", rec.Code)
	}
	if len(plugins.calls) != 0 {
		t.Fatalf("the refused query reached the store: %v", plugins.calls)
	}
	rec := serve(r, "opsA", http.MethodGet, "/logs/stored?env=envAAA&label.container=web&text=boom")
	if rec.Code != http.StatusOK {
		t.Fatalf("query on envAAA: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if len(plugins.envs) != 1 || plugins.envs[0] != "envAAA" || plugins.users[0] != "opsA" {
		t.Fatalf("the store saw env %v as %v, want envAAA as opsA", plugins.envs, plugins.users)
	}
	var sent StoredQuery
	if err := json.Unmarshal([]byte(plugins.bodies[0]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Labels["container"] != "web" || sent.Text != "boom" || sent.Limit != storedDefaultLimit {
		t.Fatalf("the store received %+v", sent)
	}
	var page struct {
		Data StoredPage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Data.Lines) != 2 || page.Data.Lines[0].Line != "newer" || page.Data.NextCursor != "c1" || !page.Data.Shared {
		t.Fatalf("want newest first with the cursor, got %+v", page.Data)
	}
	if _, leaked := page.Data.Lines[1].Labels["secret_label"]; leaked {
		t.Fatal("a label the store did not declare as a filter reached the response")
	}
}

// TestStoredQueryRefusalsAreCoded: the store's 403 is the host's denied code, without detail.
func TestStoredQueryRefusalsAreCoded(t *testing.T) {
	r, plugins := newStoredRouter(t, present(testStore()), absent)
	plugins.deny = true
	rec := serve(r, "opsA", http.MethodGet, "/logs/stored?env=envAAA")
	if rec.Code != http.StatusForbidden || envelopeCode(t, rec) != string(ErrLogsStoredDenied) {
		t.Fatalf("store refusal: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "detail") {
		t.Fatalf("a 403 must not carry a cause: %s", rec.Body.String())
	}
}

// TestShipperApplyBrokersTheManifest: the host fetches the store's manifest and hands it to the
// applier with the recorded target, as the requester, and only the target returns to the browser.
func TestShipperApplyBrokersTheManifest(t *testing.T) {
	r, plugins := newStoredRouter(t, present(testStore()), present(testApplier()))
	rec := serve(r, "opsA", http.MethodPost, "/logs/stored/shipper/apply?env=envAAA")
	if rec.Code != http.StatusOK {
		t.Fatalf("apply: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Namespace") {
		t.Fatalf("the manifest must not reach the browser: %s", rec.Body.String())
	}
	want := []string{"GET /api/demo/manifest", "POST /api/kdemo/apply"}
	if strings.Join(plugins.calls, ",") != strings.Join(want, ",") {
		t.Fatalf("calls = %v, want %v", plugins.calls, want)
	}
	var sent map[string]string
	if err := json.Unmarshal([]byte(plugins.bodies[1]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["target"] != "cluster-1" || !strings.Contains(sent["manifest"], "kind: Namespace") {
		t.Fatalf("applier received %v", sent)
	}
	for i, u := range plugins.users {
		if u != "opsA" || plugins.envs[i] != "envAAA" {
			t.Fatalf("call %d ran as %s on %s", i, u, plugins.envs[i])
		}
	}
}

// TestShipperApplyWithoutApplier: a store with no applier loaded is a coded 404, not a call.
func TestShipperApplyWithoutApplier(t *testing.T) {
	r, plugins := newStoredRouter(t, present(testStore()), absent)
	rec := serve(r, "opsA", http.MethodPost, "/logs/stored/shipper/apply?env=envAAA")
	if rec.Code != http.StatusNotFound || envelopeCode(t, rec) != string(ErrLogsApplierMissing) {
		t.Fatalf("apply without applier: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if len(plugins.calls) != 0 {
		t.Fatalf("calls = %v", plugins.calls)
	}
}

// TestShipperTargetsDropExtraFields: only id and name of each target reach the browser.
func TestShipperTargetsDropExtraFields(t *testing.T) {
	r, _ := newStoredRouter(t, present(testStore()), present(testApplier()))
	rec := serve(r, "opsA", http.MethodGet, "/logs/stored/shipper/targets?env=envAAA")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "kubeconfig") || !strings.Contains(rec.Body.String(), "prod") {
		t.Fatalf("targets: HTTP %d %s", rec.Code, rec.Body.String())
	}
}

// TestParseStoredQueryBounds holds the host's limits: range, page size, regex length, labels.
func TestParseStoredQueryBounds(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		query string
		want  error
	}{
		{"default is fine", "", nil},
		{"31 days is too long", "start=2026-11-17T11:00:00Z&end=2026-12-18T12:00:00Z", errStoredRange},
		{"30 days is fine", "start=2026-11-18T12:00:00Z&end=2026-12-18T12:00:00Z", nil},
		{"inverted range", "start=2026-12-18T12:00:00Z&end=2026-12-18T11:00:00Z", errStoredRange},
		{"limit above 1000", "limit=1001", errStoredQuery},
		{"limit zero", "limit=0", errStoredQuery},
		{"limit 1000", "limit=1000", nil},
		{"unknown mode", "mode=glob", errStoredQuery},
		{"regex too long", "mode=regex&text=" + strings.Repeat("a", storedMaxRegex+1), errStoredQuery},
		{"bad regex", "mode=regex&text=(", errStoredQuery},
		{"undeclared label", "label.pod=x", errStoredQuery},
		{"label with a newline", "label.container=" + url.QueryEscape("a\nb"), errStoredQuery},
		{"declared label", "label.container=web", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q, err := url.ParseQuery(c.query)
			if err != nil {
				t.Fatal(err)
			}
			_, err = parseStoredQuery(q, testFilters, now)
			if c.want == nil && err != nil {
				t.Fatalf("want ok, got %v", err)
			}
			if c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
		})
	}
}
