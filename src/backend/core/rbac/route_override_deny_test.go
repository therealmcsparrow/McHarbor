// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// overrideGateFixture is a user who holds containers.view and containers.delete
// through a role, so the only thing that can refuse a route is an override row.
func overrideGateFixture(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db := openRBACTestDB(t)
	createRBACTestTables(t, db)
	createGovernanceTables(t, db)
	seedRBACRole(t, db, "role_ops", `["containers.view","containers.delete"]`)
	seedRBACUserRole(t, db, "ur-1", "user-1", "role_ops", "", "")
	return NewService(db), db
}

func addOverride(t *testing.T, db *sql.DB, id string, perm Permission, effect, envID, stack, expires string) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, expires_at) VALUES (?, 'user-1', ?, ?, ?, ?, ?)`,
		id, string(perm), effect, nullableString(envID), nullableString(stack), nullableString(expires),
	); err != nil {
		t.Fatalf("seeding override %s: %v", id, err)
	}
}

type overrideGate struct {
	name string
	wrap func(svc *Service, perms ...Permission) func(http.Handler) http.Handler
}

// overrideGates covers every gate kind; each wraps the permissions it is given.
var overrideGates = []overrideGate{
	{"env", func(s *Service, p ...Permission) func(http.Handler) http.Handler { return RequirePermission(s, p[0]) }},
	{"global", func(s *Service, p ...Permission) func(http.Handler) http.Handler {
		return RequireGlobalPermission(s, p[0])
	}},
	{"stack", func(s *Service, p ...Permission) func(http.Handler) http.Handler {
		return RequireStackPermission(s, p[0], "name")
	}},
	{"any-stack", func(s *Service, p ...Permission) func(http.Handler) http.Handler {
		return RequireAnyStackPermission(s, p[0])
	}},
	{"any-global", func(s *Service, p ...Permission) func(http.Handler) http.Handler {
		return RequireAnyGlobalPermission(s, p...)
	}},
	{"any", func(s *Service, p ...Permission) func(http.Handler) http.Handler {
		return RequireAnyPermission(s, p...)
	}},
}

func serveGate(t *testing.T, mw func(http.Handler) http.Handler, userID string) int {
	t.Helper()
	router := chi.NewRouter()
	router.With(mw).Get("/stacks/{name}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/stacks/web?env=env-1", nil)
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: userID, Username: "op"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(ctx))
	return rec.Code
}

func TestRouteGatesHonourPerUserDenyOverrides(t *testing.T) {
	past := time.Now().Add(-time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	future := time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	cases := []struct {
		name   string
		seed   func(t *testing.T, db *sql.DB)
		status int
	}{
		{"no override allows", func(*testing.T, *sql.DB) {}, http.StatusOK},
		{"live deny refuses", func(t *testing.T, db *sql.DB) {
			addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
		}, http.StatusForbidden},
		{"live deny in this environment refuses", func(t *testing.T, db *sql.DB) {
			addOverride(t, db, "o1", PermContainersDelete, "deny", "env-1", "", future)
		}, http.StatusForbidden},
		{"expired deny allows", func(t *testing.T, db *sql.DB) {
			addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", past)
		}, http.StatusOK},
		{"deny for another environment allows", func(t *testing.T, db *sql.DB) {
			addOverride(t, db, "o1", PermContainersDelete, "deny", "env-2", "", "")
		}, http.StatusOK},
		{"deny for another stack allows", func(t *testing.T, db *sql.DB) {
			addOverride(t, db, "o1", PermContainersDelete, "deny", "", "other", "")
		}, http.StatusOK},
		{"deny on another permission allows", func(t *testing.T, db *sql.DB) {
			addOverride(t, db, "o1", PermContainersView, "deny", "", "", "")
		}, http.StatusOK},
	}
	for _, g := range overrideGates {
		for _, c := range cases {
			t.Run(g.name+"/"+c.name, func(t *testing.T) {
				svc, db := overrideGateFixture(t)
				c.seed(t, db)
				got := serveGate(t, g.wrap(svc, PermContainersDelete), "user-1")
				// Global gates take no environment, so a deny tied to one never reaches them.
				want := c.status
				if (g.name == "global" || g.name == "any-global") && c.name == "live deny in this environment refuses" {
					want = http.StatusOK
				}
				if got != want {
					t.Fatalf("got %d, want %d", got, want)
				}
			})
		}
	}
}

func TestStackGateRefusesDenyForThatStack(t *testing.T) {
	svc, db := overrideGateFixture(t)
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "web", "")
	if got := serveGate(t, RequireStackPermission(svc, PermContainersDelete, "name"), "user-1"); got != http.StatusForbidden {
		t.Fatalf("deny scoped to this stack: got %d, want 403", got)
	}
}

func TestAnyGatesDenyRemovesOnlyThatPermission(t *testing.T) {
	for _, g := range []overrideGate{overrideGates[4], overrideGates[5]} {
		t.Run(g.name, func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
			if got := serveGate(t, g.wrap(svc, PermContainersDelete, PermContainersView), "user-1"); got != http.StatusOK {
				t.Fatalf("one denied, another held: got %d, want 200", got)
			}
			addOverride(t, db, "o2", PermContainersView, "deny", "", "", "")
			if got := serveGate(t, g.wrap(svc, PermContainersDelete, PermContainersView), "user-1"); got != http.StatusForbidden {
				t.Fatalf("both denied: got %d, want 403", got)
			}
		})
	}
}

func TestRouteGatesLetSystemUserPastDenyOverrides(t *testing.T) {
	for _, g := range overrideGates {
		t.Run(g.name, func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			if _, err := db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect) VALUES ('s1', 'system', 'containers.delete', 'deny')`); err != nil {
				t.Fatal(err)
			}
			if got := serveGate(t, g.wrap(svc, PermContainersDelete), "system"); got != http.StatusOK {
				t.Fatalf("system user: got %d, want 200", got)
			}
		})
	}
}

func TestRouteGatesDoNotLetGrantOverridesOpenRoutes(t *testing.T) {
	for _, g := range overrideGates {
		t.Run(g.name, func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			if _, err := db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect) VALUES ('g1', 'user-1', 'users.manage', 'grant')`); err != nil {
				t.Fatal(err)
			}
			if got := serveGate(t, g.wrap(svc, PermUsersManage), "user-1"); got != http.StatusForbidden {
				t.Fatalf("grant override opened a route: got %d, want 403", got)
			}
		})
	}
}

func TestRouteGatesFailClosedWhenOverrideLookupFails(t *testing.T) {
	for _, g := range overrideGates {
		t.Run(g.name, func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			if _, err := db.Exec(`DROP TABLE user_permissions`); err != nil {
				t.Fatal(err)
			}
			if got := serveGate(t, g.wrap(svc, PermContainersDelete), "user-1"); got != http.StatusInternalServerError {
				t.Fatalf("lookup error: got %d, want 500", got)
			}
		})
	}
}

func TestRouteGateRecordsOverrideDenial(t *testing.T) {
	svc, db := overrideGateFixture(t)
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	var recorded []Permission
	svc.deniedAudit = (func(_ *http.Request, _ *auth.User, perm Permission, _ string) { recorded = append(recorded, perm) })
	if got := serveGate(t, RequirePermission(svc, PermContainersDelete), "user-1"); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
	if len(recorded) != 1 || recorded[0] != PermContainersDelete {
		t.Fatalf("denial not recorded: %v", recorded)
	}
}

// TestSelfServiceRoutesIgnoreDenyOnAccountSelfManage: self-service routes (MFA enrolment, sudo,
// break-glass activation, profile) behave exactly as before deny overrides existed. A deny on
// account.self.manage must not lock a person out of securing their own account.
func TestSelfServiceRoutesIgnoreDenyOnAccountSelfManage(t *testing.T) {
	svc, db := overrideGateFixture(t)
	addOverride(t, db, "o1", PermAccountSelfManage, "deny", "", "", "")

	if got := serveGate(t, RequireSelfService(svc), "user-1"); got != http.StatusOK {
		t.Fatalf("self service session: got %d, want 200", got)
	}
	key := &APIKeyPrincipal{KeyID: "k", Scopes: []Permission{PermAccountSelfManage}}
	if got := callSelfGate(t, RequireSelfService(svc), "/x", key); got != http.StatusOK {
		t.Fatalf("self service key holding the scope: got %d, want 200", got)
	}

	router := chi.NewRouter()
	router.With(RequireAccountPermission(svc, "id")).Get("/users/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/users/user-1", nil)
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user-1", Username: "op"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("account permission on self: got %d, want 200", rec.Code)
	}
}

// TestOverrideDenyLookupSkipsTheSystemPrincipals reaches routeOverrideDenied itself:
// the gates let "system" through before they get there, so only a direct call fails
// when the system-principal clause is removed. A person's deny row is still found.
func TestOverrideDenyLookupSkipsTheSystemPrincipals(t *testing.T) {
	svc, db := overrideGateFixture(t)
	for _, id := range []string{"system", "__legacy_owner__", "user-1"} {
		if _, err := db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect) VALUES (?, ?, 'containers.delete', 'deny')`, "d-"+id, id); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/x?env=env-1", nil)
	for _, c := range []struct {
		user string
		want bool
	}{{"system", false}, {"__legacy_owner__", false}, {"user-1", true}} {
		got, err := svc.routeOverrideDenied(req, c.user, "env-1", "", PermContainersDelete)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("%s: denied = %v, want %v", c.user, got, c.want)
		}
	}
}

// TestGateWrappersRecordTheDenial: every gate kind records a role refusal the way
// RequirePermission does, so the denied-audit trail and alert hook see it.
func TestGateWrappersRecordTheDenial(t *testing.T) {
	for _, g := range overrideGates {
		t.Run(g.name, func(t *testing.T) {
			svc, _ := overrideGateFixture(t)
			var recorded []Permission
			svc.deniedAudit = func(_ *http.Request, _ *auth.User, perm Permission, _ string) { recorded = append(recorded, perm) }
			if got := serveGate(t, g.wrap(svc, PermUsersManage), "user-1"); got != http.StatusForbidden {
				t.Fatalf("got %d, want 403", got)
			}
			if len(recorded) != 1 || recorded[0] != PermUsersManage {
				t.Fatalf("denial not recorded: %v", recorded)
			}
		})
	}
}

// TestGateWrappersRecordTheOverrideDenial: the same when a deny override refuses.
func TestGateWrappersRecordTheOverrideDenial(t *testing.T) {
	for _, g := range overrideGates {
		t.Run(g.name, func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
			var recorded []Permission
			svc.deniedAudit = func(_ *http.Request, _ *auth.User, perm Permission, _ string) { recorded = append(recorded, perm) }
			if got := serveGate(t, g.wrap(svc, PermContainersDelete), "user-1"); got != http.StatusForbidden {
				t.Fatalf("got %d, want 403", got)
			}
			if len(recorded) != 1 || recorded[0] != PermContainersDelete {
				t.Fatalf("denial not recorded: %v", recorded)
			}
		})
	}
}
