// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const pluginDeleteCategory = "plugin:x.things.delete"

type pluginFixture struct {
	db    *sql.DB
	svc   *Service
	root  http.Handler
	calls atomic.Int32
}

// newPluginFixture serves two plugin routes through a real router.PluginRouter whose
// protected chain is the approval gate, so the gate sees what it sees in production.
func newPluginFixture(t *testing.T, checker PermissionChecker) *pluginFixture {
	t.Helper()
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"x.things.delete", "x.things.manage"} {
		if _, err := database.Exec(`INSERT INTO plugin_permissions (origin, permission_key, description, scope) VALUES ('addon-x', ?, '', 'global')`, key); err != nil {
			t.Fatal(err)
		}
	}
	f := &pluginFixture{db: database, svc: NewService(database, fakeEnc{})}
	gate := NewGate(f.svc, checker, audit.NewLogger(database, "s"), slog.Default(), nil)
	session := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			id := req.Header.Get("X-User")
			req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: id, Username: id}))
			next.ServeHTTP(w, req)
		})
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	pr := router.NewPluginRouter(slog.Default())
	pr.SetChains(nil, nil, func(next http.Handler) http.Handler { return session(gate.Middleware(next)) })
	pr.Set("addon-x", []router.PluginRoute{
		{Method: http.MethodPost, Pattern: "/x/things/{id}/delete", AuthClass: router.PluginAuthProtected, Permission: "x.things.delete", Handler: handler},
		{Method: http.MethodPost, Pattern: "/x/things/{id}/rename", AuthClass: router.PluginAuthProtected, Permission: "x.things.manage", Handler: handler},
		{Method: http.MethodPost, Pattern: "/x/open", AuthClass: router.PluginAuthProtected, Handler: handler},
	})
	root := chi.NewRouter()
	root.Mount("/api", pr)
	f.root = root
	return f
}

func (f *pluginFixture) do(method, path, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	req.Header.Set("X-User", user)
	rec := httptest.NewRecorder()
	f.root.ServeHTTP(rec, req)
	return rec
}

func (f *pluginFixture) rule(t *testing.T, category string) {
	t.Helper()
	if _, err := f.svc.CreateRule(context.Background(), RuleInput{Category: category, RequiredApprovers: 1, ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
}

func TestPluginActionMatchedByARuleIsHeld(t *testing.T) {
	f := newPluginFixture(t, allowAll{allowed: map[string]bool{"req": true}})
	f.rule(t, pluginDeleteCategory)

	rec := f.do("POST", "/api/x/things/t42/delete?env=e1", "req")
	id := heldID(t, rec)
	if f.calls.Load() != 0 {
		t.Fatal("a held plugin action reached the plugin handler")
	}
	req, err := f.svc.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if req.Category != pluginDeleteCategory || req.ResourceName != "t42" || req.Method != "POST" ||
		req.RoutePattern != "/api/x/things/{id}/delete" || req.Path != "/api/x/things/t42/delete?env=e1" || req.Status != StatusPending {
		t.Fatalf("held plugin request: %+v", req)
	}
}

func TestPluginActionNoRuleMatchesPassesUntouched(t *testing.T) {
	f := newPluginFixture(t, allowAll{allowed: map[string]bool{"req": true}})
	f.rule(t, pluginDeleteCategory)

	for _, path := range []string{"/api/x/things/t42/rename", "/api/x/open"} {
		if rec := f.do("POST", path, "req"); rec.Code != http.StatusNoContent {
			t.Fatalf("%s: status %d, want the plugin handler's 204", path, rec.Code)
		}
	}
	if f.calls.Load() != 2 {
		t.Fatalf("handler calls = %d, want 2", f.calls.Load())
	}
}

func TestPluginActionCallerWithoutPermissionIsNotQueued(t *testing.T) {
	f := newPluginFixture(t, allowAll{allowed: map[string]bool{}})
	f.rule(t, pluginDeleteCategory)

	f.do("POST", "/api/x/things/t42/delete", "nobody")
	if f.calls.Load() != 1 {
		t.Fatal("a caller the plugin route would refuse must reach its own gate, not the queue")
	}
	if items, _, err := f.svc.List(context.Background(), "", "", 1, 25); err != nil || len(items) != 0 {
		t.Fatalf("queued for an unauthorised caller: %d %v", len(items), err)
	}
}

func TestPluginCategoryKnownOnlyWithAPermissionKey(t *testing.T) {
	for key, want := range map[string]bool{
		"plugin:x.things.delete": true,
		"plugin:":                false,
		"plugin:Bad Key":         false,
		"plugin:nodots":          false,
		"x.things.delete":        false,
		CategoryContainerRemove:  true,
	} {
		if got := KnownCategory(key); got != want {
			t.Errorf("KnownCategory(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestPluginRuleRefusesAKeyNoPluginDeclares(t *testing.T) {
	f := newPluginFixture(t, allowAll{})
	ctx := context.Background()
	in := RuleInput{Category: "plugin:x.things.vanish", RequiredApprovers: 1, ExpiryMinutes: 60}
	if _, err := f.svc.CreateRule(ctx, in, "admin"); !errors.Is(err, ErrUnknownPluginPermission) {
		t.Fatalf("create with an undeclared key: %v, want ErrUnknownPluginPermission", err)
	}
	ok, err := f.svc.CreateRule(ctx, RuleInput{Category: pluginDeleteCategory, RequiredApprovers: 1, ExpiryMinutes: 60}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateRule(ctx, ok.ID, in); !errors.Is(err, ErrUnknownPluginPermission) {
		t.Fatalf("update to an undeclared key: %v, want ErrUnknownPluginPermission", err)
	}
	if _, err := f.svc.CreateRule(ctx, RuleInput{Category: "plugin:containers.manage", RequiredApprovers: 1, ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatalf("a host key a plugin route consumes is in the catalog: %v", err)
	}
}

func TestUnknownPluginPermissionAnswers400WithAReason(t *testing.T) {
	h := &Handler{app: &router.AppDeps{Logger: slog.Default()}}
	rec := httptest.NewRecorder()
	h.writeError(rec, httptest.NewRequest("POST", "/api/approvals/rules", nil), "create rule", ErrUnknownPluginPermission)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"reason":"unknown_plugin_permission"`) || !strings.Contains(rec.Body.String(), `"code"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

// policyAware answers key-only RouteDecision for everyone but lets a plugin route's policy
// decision (DecidePluginRoute) refuse the users in denied, as a policy bound to the plugin's
// resource type would.
type policyAware struct {
	allowAll
	denied map[string]bool
	gotPat atomic.Value
}

func (p *policyAware) DecidePluginRoute(_ *http.Request, userID, _, _, pattern string) (bool, error) {
	p.gotPat.Store(pattern)
	return !p.denied[userID], nil
}

func TestPluginHoldAppliesTheRoutesOwnDecision(t *testing.T) {
	checker := &policyAware{allowAll: allowAll{allowed: map[string]bool{"blocked": true, "ok": true}}, denied: map[string]bool{"blocked": true}}
	f := newPluginFixture(t, checker)
	f.rule(t, pluginDeleteCategory)

	f.do("POST", "/api/x/things/t1/delete", "blocked")
	if f.calls.Load() != 1 {
		t.Fatal("a caller the route's policy would refuse must reach the route's own gate, not the queue")
	}
	if items, _, err := f.svc.List(context.Background(), "", "", 1, 25); err != nil || len(items) != 0 {
		t.Fatalf("queued for a caller the route would refuse: %d %v", len(items), err)
	}
	heldID(t, f.do("POST", "/api/x/things/t2/delete", "ok"))
	if f.calls.Load() != 1 {
		t.Fatal("an allowed caller must be held, not run")
	}
	if got, _ := checker.gotPat.Load().(string); got != "/api/x/things/{id}/delete" {
		t.Fatalf("decision pattern = %q, want the declared absolute path", got)
	}
}
