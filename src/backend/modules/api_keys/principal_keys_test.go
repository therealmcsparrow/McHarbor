// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// principalFixture mounts the principal-key routes behind the real permission
// middleware. Callers: adm-both holds users.manage and api_keys.manage, adm-users
// and adm-keys hold one each, adm-wild holds the wildcard, per-1 holds nothing.
// svc-1 is a service principal holding only containers.view; per-1 is a person.
type principalFixture struct {
	db  *sql.DB
	mux http.Handler
	svc *rbac.Service
}

func newPrincipalFixture(t *testing.T) *principalFixture {
	t.Helper()
	return buildPrincipalFixture(t, false)
}

// newPrincipalFixtureWithAuth is newPrincipalFixture with the real auth service, so the step-up
// gate runs, and an X-Key header that makes the request an API key of adm-both.
func newPrincipalFixtureWithAuth(t *testing.T) *principalFixture {
	t.Helper()
	return buildPrincipalFixture(t, true)
}

func buildPrincipalFixture(t *testing.T, withAuth bool) *principalFixture {
	t.Helper()
	database := openMigratedAPIKeysDB(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	for _, id := range []string{"adm-both", "adm-users", "adm-keys", "adm-wild", "per-1"} {
		exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, id, id)
	}
	exec(`INSERT INTO users (id, username, password_hash, principal_kind) VALUES ('svc-1', 'svc-1', 'x', 'service')`)
	roles := map[string]string{
		"r-both":  `["users.manage","api_keys.manage"]`,
		"r-users": `["users.manage"]`,
		"r-keys":  `["api_keys.manage"]`,
		"r-wild":  `["*"]`,
		"r-svc":   `["containers.view"]`,
	}
	for id, perms := range roles {
		exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, id, id, perms)
	}
	for user, role := range map[string]string{
		"adm-both": "r-both", "adm-users": "r-users", "adm-keys": "r-keys", "adm-wild": "r-wild", "svc-1": "r-svc",
	} {
		exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, ?, ?, NULL)`, "ur-"+user, user, role)
	}

	app := &router.AppDeps{
		DB:          database,
		RBACService: rbac.NewService(database),
		AuditLog:    audit.NewLogger(database, "test-secret"),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if withAuth {
		app.AuthService = auth.NewService(database)
	}
	mux := chi.NewRouter()
	mux.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get("X-User")
			ctx := context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: id, Username: id})
			if key := r.Header.Get("X-Key"); key != "" {
				ctx = rbac.WithAPIKey(ctx, &rbac.APIKeyPrincipal{KeyID: key, RoleIDs: []string{"r-both", "r-appr-adm"}})
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	mux.Route("/api", func(r chi.Router) {
		mountRoutes(apispec.NewRouter(r, apispec.NewRegistry(), "/api", apispec.GroupProtected), app, NewHandler(app))
	})
	return &principalFixture{db: database, mux: mux, svc: app.RBACService}
}

func (f *principalFixture) do(method, path, caller, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-User", caller)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

// grantDecide gives user approvals.decide globally, which issuing on-behalf keys needs.
func (f *principalFixture) grantDecide(t *testing.T, user string) {
	t.Helper()
	for _, stmt := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('r-appr-adm', 'r-appr-adm', '["approvals.decide"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-appr-adm', '` + user + `', 'r-appr-adm', NULL)`,
	} {
		if _, err := f.db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	f.svc.InvalidateCache(user)
}

func (f *principalFixture) keyCount(t *testing.T, userID string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM api_keys WHERE user_id = ?`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const svcKeyBody = `{"name":"home-assistant","roleIds":["r-svc"]}`

func TestPrincipalKeyRefusesPerson(t *testing.T) {
	f := newPrincipalFixture(t)
	f.grantDecide(t, "adm-both")

	rec := f.do(http.MethodPost, "/api/users/per-1/api-keys", "adm-both", `{"name":"x","scopes":["containers.view"]}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(ErrAPIKeyPrincipalNotService)) {
		t.Fatalf("person target: %d %s, want 400 %s", rec.Code, rec.Body.String(), ErrAPIKeyPrincipalNotService)
	}
	if n := f.keyCount(t, "per-1"); n != 0 {
		t.Fatalf("a key was minted for a person (%d rows)", n)
	}
	// An admin cannot be turned into a key holder through this route either.
	if rec := f.do(http.MethodPost, "/api/users/adm-both/api-keys", "adm-both", svcKeyBody); rec.Code != http.StatusBadRequest {
		t.Fatalf("admin target: %d, want 400", rec.Code)
	}
	if rec := f.do(http.MethodPost, "/api/users/nobody/api-keys", "adm-both", svcKeyBody); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown target: %d, want 404", rec.Code)
	}
	for _, path := range []string{"/api/users/per-1/api-keys"} {
		if rec := f.do(http.MethodGet, path, "adm-both", ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s: %d, want 400", path, rec.Code)
		}
	}
}

func TestPrincipalKeyNeedsBothPerms(t *testing.T) {
	f := newPrincipalFixture(t)
	f.grantDecide(t, "adm-both")

	for _, caller := range []string{"adm-users", "adm-keys", "per-1"} {
		for _, call := range []struct{ method, path, body string }{
			{http.MethodPost, "/api/users/svc-1/api-keys", svcKeyBody},
			{http.MethodGet, "/api/users/svc-1/api-keys", ""},
			{http.MethodDelete, "/api/users/svc-1/api-keys/any", ""},
		} {
			if rec := f.do(call.method, call.path, caller, call.body); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s as %s: %d, want 403", call.method, call.path, caller, rec.Code)
			}
		}
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("a refused call minted %d keys", n)
	}

	rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-both", svcKeyBody)
	if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), string(ErrAPIKeyPrincipalKeysRetired)) {
		t.Fatalf("both permissions: %d %s, want 410 %s", rec.Code, rec.Body.String(), ErrAPIKeyPrincipalKeysRetired)
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("keys for svc-1 = %d, want none: such a key could never authenticate", n)
	}
}

// TestPrincipalKeyIgnoresAnABACAllowPolicy: an allow policy bound to both keys must not let a
// role-less user mint, read or revoke a service principal's credentials. The routes use the
// global gate, which answers from roles alone; the per-environment gate would let the policy decide.
func TestPrincipalKeyIgnoresAnABACAllowPolicy(t *testing.T) {
	f := newPrincipalFixture(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := f.db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	if err := rbac.UpsertCatalog(f.db); err != nil { // policy bindings reference the permission catalog
		t.Fatal(err)
	}
	exec(`UPDATE settings SET value = 'true' WHERE key = 'rbac_v3_enabled'`)
	f.svc.SetPolicyService(rbac.NewPolicyService(f.db))
	f.svc.SetAttributeBundle(rbac.NewAttributeBundle(nil, nil))
	f.svc.SetExecutor(rbac.NewABACExecutor(nil))
	f.svc.SetRolloutV3(rbac.NewRolloutV3(f.db))
	for i, perm := range []string{"users.manage", "api_keys.manage"} {
		id := "allow-" + perm
		exec(`INSERT INTO rbac_policies (id, name, description, effect, resource_type, expression, priority, enabled, created_by)
			VALUES (?, ?, '', 'allow', '', 'true', ?, 1, 'adm-wild')`, id, id, 10+i)
		exec(`INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES (?, ?, ?)`, id+"-b", id, perm)
	}
	// The policy is live: it would grant per-1 both keys if a gate asked it.
	for _, perm := range []rbac.Permission{rbac.PermUsersManage, rbac.PermAPIKeysManage} {
		if matched, allow := f.svc.PolicyDecision(context.Background(), rbac.AuthzRequest{UserID: "per-1", Permission: perm}); !matched || !allow {
			t.Fatalf("setup: the allow policy for %s is not live (matched=%v allow=%v)", perm, matched, allow)
		}
	}

	for _, call := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/users/svc-1/api-keys", svcKeyBody},
		{http.MethodGet, "/api/users/svc-1/api-keys", ""},
		{http.MethodDelete, "/api/users/svc-1/api-keys/any", ""},
	} {
		if rec := f.do(call.method, call.path, "per-1", call.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as a role-less user under an ABAC allow: %d, want 403", call.method, call.path, rec.Code)
		}
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("an ABAC allow minted %d keys", n)
	}
}

// TestPrincipalKeyCreationIsRetired: the Bearer check refuses every service-principal key a trust
// policy did not mint, so the route mints nothing, whatever the caller holds or asks for, and
// writes no created row; a person and an unknown account keep their own answers.
func TestPrincipalKeyCreationIsRetired(t *testing.T) {
	f := newPrincipalFixture(t)
	for _, body := range []string{svcKeyBody, `{"name":"x","scopes":["*"]}`, `{}`, `not json`} {
		rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-wild", body)
		if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), string(ErrAPIKeyPrincipalKeysRetired)) {
			t.Errorf("%s: %d %s, want 410 %s", body, rec.Code, rec.Body.String(), ErrAPIKeyPrincipalKeysRetired)
		}
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("the retired route minted %d keys", n)
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'api_key.created_for_principal'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("created_for_principal rows = %d (%v), want 0", n, err)
	}
	if rec := f.do(http.MethodPost, "/api/users/per-1/api-keys", "adm-wild", svcKeyBody); rec.Code != http.StatusBadRequest {
		t.Fatalf("a person: %d, want 400", rec.Code)
	}
	if rec := f.do(http.MethodPost, "/api/users/nobody/api-keys", "adm-wild", svcKeyBody); rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown account: %d, want 404", rec.Code)
	}
}

// TestPrincipalKeyListAndRevokeStayWithinThePrincipal: the per-principal list shows
// only that principal's keys, and a revoke through it cannot reach another owner's key.
func TestPrincipalKeyListAndRevokeStayWithinThePrincipal(t *testing.T) {
	f := newPrincipalFixture(t)
	svc := NewService(f.db, rbac.NewService(f.db))
	own, err := svc.Create(context.Background(), "svc-1", &CreateAPIKeyInput{Name: "ha", Scopes: []string{"containers.view"}})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Create(context.Background(), "per-1", &CreateAPIKeyInput{Name: "personal", Scopes: []string{"containers.view"}})
	if err != nil {
		t.Fatal(err)
	}

	rec := f.do(http.MethodGet, "/api/users/svc-1/api-keys", "adm-both", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), own.ID) || strings.Contains(rec.Body.String(), other.ID) || strings.Contains(rec.Body.String(), own.Key) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.do(http.MethodDelete, "/api/users/svc-1/api-keys/"+other.ID, "adm-both", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("revoking another owner's key through the principal route: %d, want 404", rec.Code)
	}
	if got := mustGetFrom(t, svc, other.ID); !got.IsActive {
		t.Fatal("another owner's key was revoked")
	}
	if rec := f.do(http.MethodDelete, "/api/users/svc-1/api-keys/"+own.ID, "adm-both", ""); rec.Code != http.StatusOK {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body.String())
	}
	if got := mustGetFrom(t, svc, own.ID); got.IsActive {
		t.Fatal("the principal's key is still active after revoke")
	}
}

// TestPrincipalKeyRoutesCoexistWithTheUsersSubrouter: the users module mounts /users as a
// subrouter, and these routes sit under the same prefix from another module. Whichever
// registers first, both must keep answering.
func TestPrincipalKeyRoutesCoexistWithTheUsersSubrouter(t *testing.T) {
	for _, usersFirst := range []bool{true, false} {
		f := newPrincipalFixture(t)
		app := &router.AppDeps{DB: f.db, RBACService: rbac.NewService(f.db), AuditLog: audit.NewLogger(f.db, "s"),
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
		mux := chi.NewRouter()
		mux.Route("/api", func(r chi.Router) {
			usersModule := func() {
				r.Route("/users", func(r chi.Router) {
					r.Route("/{id}", func(r chi.Router) {
						r.Get("/roles", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
					})
				})
			}
			if usersFirst {
				usersModule()
			}
			mountRoutes(apispec.NewRouter(r, apispec.NewRegistry(), "/api", apispec.GroupProtected), app, NewHandler(app))
			if !usersFirst {
				usersModule()
			}
		})
		ask := func(method, path string) int {
			req := httptest.NewRequest(method, path, nil)
			req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "adm-both", Username: "adm-both"}))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			return rec.Code
		}
		if got := ask(http.MethodGet, "/api/users/svc-1/roles"); got != http.StatusTeapot {
			t.Errorf("usersFirst=%v: users route = %d, want 418", usersFirst, got)
		}
		if got := ask(http.MethodGet, "/api/users/svc-1/api-keys"); got != http.StatusOK {
			t.Errorf("usersFirst=%v: principal route = %d, want 200", usersFirst, got)
		}
	}
}

func mustGetFrom(t *testing.T, svc *Service, id string) *APIKey {
	t.Helper()
	key, err := svc.Get(context.Background(), id)
	if err != nil || key == nil {
		t.Fatalf("Get(%s) = %v, %v", id, key, err)
	}
	return key
}
