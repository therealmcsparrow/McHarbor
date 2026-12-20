// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// serveGateWithKey is serveGate for a request that authenticated with key.
func serveGateWithKey(t *testing.T, mw func(http.Handler) http.Handler, key *APIKeyPrincipal) int {
	t.Helper()
	router := chi.NewRouter()
	router.With(mw).Get("/stacks/{name}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/stacks/web?env=env-1", nil)
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user-1", Username: "op"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(WithAPIKey(ctx, key)))
	return rec.Code
}

func captureOverrides(svc *Service) *[]BreakGlassOverride {
	got := &[]BreakGlassOverride{}
	svc.breakGlassOverride = func(_ context.Context, _ *http.Request, o BreakGlassOverride) { *got = append(*got, o) }
	return got
}

// TestBreakGlassSetsAPerUserDenyAsideAndAuditsIt: every gate kind refuses a denied user
// without break-glass and lets them through with an open session, recording the deny row
// and the session each time. An expired session and an API key change nothing.
func TestBreakGlassSetsAPerUserDenyAsideAndAuditsIt(t *testing.T) {
	for _, g := range overrideGates {
		t.Run(g.name, func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			overrides := captureOverrides(svc)
			addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")

			if got := serveGate(t, g.wrap(svc, PermContainersDelete), "user-1"); got != http.StatusForbidden {
				t.Fatalf("deny without break-glass: got %d, want 403", got)
			}
			openSession(t, db, "bg-old", "user-1", time.Now().Add(-time.Minute))
			if got := serveGate(t, g.wrap(svc, PermContainersDelete), "user-1"); got != http.StatusForbidden {
				t.Fatalf("deny with an expired session: got %d, want 403", got)
			}
			if len(*overrides) != 0 {
				t.Fatalf("nothing was set aside, yet %d overrides were recorded", len(*overrides))
			}

			openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))
			if got := serveGate(t, g.wrap(svc, PermContainersDelete), "user-1"); got != http.StatusOK {
				t.Fatalf("deny under break-glass: got %d, want 200", got)
			}
			if len(*overrides) != 1 {
				t.Fatalf("break-glass let a denied request through: %d audit records, want 1", len(*overrides))
			}
			o := (*overrides)[0]
			if o.DenyID != "o1" || o.SessionID != "bg-1" || o.Permission != PermContainersDelete || o.UserID != "user-1" {
				t.Fatalf("audit record = %+v, want deny o1, session bg-1, containers.delete", o)
			}

			key := &APIKeyPrincipal{KeyID: "k", Scopes: []Permission{PermContainersDelete}}
			if got := serveGateWithKey(t, g.wrap(svc, PermContainersDelete), key); got != http.StatusForbidden {
				t.Fatalf("API key under the owner's break-glass: got %d, want 403", got)
			}
		})
	}
}

// TestBreakGlassSetsTheDenyAsideInHandlerChecksAndAuthorize covers the paths that decide
// without route middleware: the deny-aware helpers, ExplicitlyDenied and Authorize.
func TestBreakGlassSetsTheDenyAsideInHandlerChecksAndAuthorize(t *testing.T) {
	svc, db := overrideGateFixture(t)
	overrides := captureOverrides(svc)
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	ctx := context.Background()
	req := httptest.NewRequest(http.MethodGet, "/x?env=env-1", nil)
	check := func(want bool) {
		t.Helper()
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err != nil || ok != want {
			t.Fatalf("HasPermissionUnlessDenied = %v, %v, want %v", ok, err, want)
		}
		if ok, err := svc.HasStackPermissionUnlessDenied(ctx, "user-1", "env-1", "web", PermContainersDelete); err != nil || ok != want {
			t.Fatalf("HasStackPermissionUnlessDenied = %v, %v, want %v", ok, err, want)
		}
		if denied, err := svc.ExplicitlyDenied(req, "user-1", PermContainersDelete, "env-1"); err != nil || denied == want {
			t.Fatalf("ExplicitlyDenied = %v, %v, want %v", denied, err, !want)
		}
		if ok, err := svc.AuthorizeContext(ctx, AuthzRequest{UserID: "user-1", Permission: PermContainersDelete, EnvironmentID: "env-1"}); err != nil || ok != want {
			t.Fatalf("Authorize = %v, %v, want %v", ok, err, want)
		}
	}
	check(false)
	if len(*overrides) != 0 {
		t.Fatalf("no session, yet %d overrides recorded", len(*overrides))
	}
	openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))
	check(true)
	if len(*overrides) != 4 {
		t.Fatalf("each check break-glass let through must be audited: %d records, want 4", len(*overrides))
	}
}

// TestExplainAgreesWithTheGateUnderBreakGlass: the simulator reports the same answer as
// the route gate and Authorize with and without break-glass, and writes no audit row.
func TestExplainAgreesWithTheGateUnderBreakGlass(t *testing.T) {
	svc, db := overrideGateFixture(t)
	overrides := captureOverrides(svc)
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	ctx := context.Background()
	for _, session := range []bool{false, true} {
		if session {
			openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))
		}
		*overrides = nil
		exp, err := svc.Explain(ctx, ExplainRequest{UserID: "user-1", EnvironmentID: "env-1", Permission: PermContainersDelete})
		if err != nil {
			t.Fatal(err)
		}
		if len(*overrides) != 0 {
			t.Fatalf("session=%v: explain wrote %d audit records", session, len(*overrides))
		}
		gate := serveGate(t, RequirePermission(svc, PermContainersDelete), "user-1") == http.StatusOK
		authorized, err := svc.AuthorizeContext(ctx, AuthzRequest{UserID: "user-1", Permission: PermContainersDelete, EnvironmentID: "env-1"})
		if err != nil {
			t.Fatal(err)
		}
		if gate != session || exp.Allowed != gate || exp.PolicyAllowed != authorized || authorized != session {
			t.Fatalf("session=%v: gate=%v explain allowed=%v policyAllowed=%v authorize=%v", session, gate, exp.Allowed, exp.PolicyAllowed, authorized)
		}
		if exp.OverrideDenied == session || exp.DenyWaived != session {
			t.Fatalf("session=%v: overrideDenied=%v denyWaived=%v", session, exp.OverrideDenied, exp.DenyWaived)
		}
	}
}

// TestDefaultBreakGlassOverrideHookWritesTheAuditRow: the wired hook leaves a row that
// names the deny and the session, one per request.
func TestDefaultBreakGlassOverrideHookWritesTheAuditRow(t *testing.T) {
	database, svc, _ := openAgreementDB(t)
	svc.breakGlassOverride = DefaultBreakGlassOverrideHook(audit.NewLogger(database, ""))
	for _, q := range []string{
		`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d-1', 'alice', 'containers.manage', 'deny', 'alice')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	count := func() int {
		t.Helper()
		var n int
		if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ? AND entity_id = 'alice'
			AND details LIKE '%deny_id=d-1%' AND details LIKE '%break_glass_session=bg-1%' AND details LIKE '%permission=containers.manage%'`,
			ActionBreakGlassDenyOverridden).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := gateCall(t, svc, "alice", "env-dev"); got != http.StatusForbidden {
		t.Fatalf("deny without break-glass: got %d, want 403", got)
	}
	if _, err := database.Exec(`INSERT INTO break_glass_sessions (id, user_id, reason, started_at, expires_at) VALUES ('bg-1', 'alice', 'outage', ?, ?)`,
		time.Now().UTC().Format(time.RFC3339), time.Now().Add(time.Hour).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		if got := gateCall(t, svc, "alice", "env-dev"); got != http.StatusOK {
			t.Fatalf("deny under break-glass: got %d, want 200", got)
		}
		if got := count(); got != i {
			t.Fatalf("after %d requests: %d audit rows, want %d", i, got, i)
		}
	}
}

// anyGates are the two any-of route gates.
var anyGates = []overrideGate{
	{"any-global", RequireAnyGlobalPermission},
	{"any", RequireAnyPermission},
}

// TestAnyGatesDenyOnAnyListedKeyClosesTheGate: a live deny on either listed key refuses
// although the other key is held, the refusal records the denied key, and break-glass
// sets the deny aside as it does on every other gate.
func TestAnyGatesDenyOnAnyListedKeyClosesTheGate(t *testing.T) {
	for _, g := range anyGates {
		for _, denied := range []Permission{PermContainersDelete, PermContainersView} {
			t.Run(g.name+"/"+string(denied), func(t *testing.T) {
				svc, db := overrideGateFixture(t)
				var recorded []Permission
				svc.deniedAudit = func(_ *http.Request, _ *auth.User, perm Permission, _ string) { recorded = append(recorded, perm) }
				gate := g.wrap(svc, PermContainersDelete, PermContainersView)
				if got := serveGate(t, gate, "user-1"); got != http.StatusOK {
					t.Fatalf("no deny: got %d, want 200", got)
				}
				addOverride(t, db, "o1", denied, "deny", "", "", "")
				if got := serveGate(t, gate, "user-1"); got != http.StatusForbidden {
					t.Fatalf("deny on %s, the other key held: got %d, want 403", denied, got)
				}
				if len(recorded) != 1 || recorded[0] != denied {
					t.Fatalf("recorded %v, want the denied key %s", recorded, denied)
				}
				openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))
				if got := serveGate(t, gate, "user-1"); got != http.StatusOK {
					t.Fatalf("deny under break-glass: got %d, want 200", got)
				}
			})
		}
	}
}

// TestAnyOfHandlerCheckDenyOnAnyListedKeyRefuses is the same rule for the handler helper.
func TestAnyOfHandlerCheckDenyOnAnyListedKeyRefuses(t *testing.T) {
	svc, db := overrideGateFixture(t)
	ctx := context.Background()
	check := func() bool {
		t.Helper()
		ok, err := svc.HasAnyPermissionUnlessDenied(ctx, "user-1", "env-1", PermUsersManage, PermContainersView)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !check() {
		t.Fatal("containers.view held, no deny: want allowed")
	}
	addOverride(t, db, "o1", PermUsersManage, "deny", "", "", "")
	if check() {
		t.Fatal("deny on a listed key the user does not even hold must still close the check")
	}
	openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))
	if !check() {
		t.Fatal("break-glass must set the deny aside")
	}
}

// TestExplainAgreesWithAnyGates: for each deny scenario the simulator's any-of answer over
// one Explanation per key matches the live any-of gate, and each key's PolicyAllowed
// matches Authorize.
func TestExplainAgreesWithAnyGates(t *testing.T) {
	scenarios := []struct {
		name    string
		denies  []Permission
		session bool
	}{
		{"none", nil, false},
		{"deny first", []Permission{PermContainersDelete}, false},
		{"deny second", []Permission{PermContainersView}, false},
		{"deny both", []Permission{PermContainersDelete, PermContainersView}, false},
		{"deny under break-glass", []Permission{PermContainersView}, true},
	}
	keys := []Permission{PermContainersDelete, PermContainersView}
	for _, g := range anyGates {
		for _, sc := range scenarios {
			t.Run(g.name+"/"+sc.name, func(t *testing.T) {
				svc, db := overrideGateFixture(t)
				for i, p := range sc.denies {
					addOverride(t, db, "o"+string(rune('1'+i)), p, "deny", "", "", "")
				}
				if sc.session {
					openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))
				}
				scope, env := ScopeEnvironment, "env-1"
				if g.name == "any-global" {
					scope, env = ScopeGlobal, ""
				}
				var decisions []*Explanation
				for _, k := range keys {
					exp, err := svc.Explain(context.Background(), ExplainRequest{UserID: "user-1", EnvironmentID: env, Permission: k, Scope: scope})
					if err != nil {
						t.Fatal(err)
					}
					authorized, err := svc.AuthorizeContext(context.Background(), AuthzRequest{UserID: "user-1", Permission: k, EnvironmentID: env})
					if err != nil {
						t.Fatal(err)
					}
					if exp.PolicyAllowed != authorized {
						t.Fatalf("%s: explain policyAllowed=%v, authorize=%v", k, exp.PolicyAllowed, authorized)
					}
					decisions = append(decisions, exp)
				}
				gate := serveGate(t, g.wrap(svc, keys...), "user-1") == http.StatusOK
				if AnyOfAllowed(decisions) != gate {
					t.Fatalf("explain any-of=%v, gate=%v", AnyOfAllowed(decisions), gate)
				}
				if want := len(sc.denies) == 0 || sc.session; gate != want {
					t.Fatalf("gate=%v, want %v", gate, want)
				}
			})
		}
	}
}

// TestAnyGlobalGateCountsEveryKeyThatDecided: with no listed key held, the denial metric
// names all of them, not only the first.
func TestAnyGlobalGateCountsEveryKeyThatDecided(t *testing.T) {
	svc, _ := overrideGateFixture(t)
	if got := serveGate(t, RequireAnyGlobalPermission(svc, PermUsersManage, PermEnvironmentsManage), "user-1"); got != http.StatusForbidden {
		t.Fatalf("got %d, want 403", got)
	}
	rec := httptest.NewRecorder()
	telemetry.Handler("").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
	if !strings.Contains(rec.Body.String(), `permission="users.manage|environments.manage"`) {
		t.Fatal("the denial metric must name every key the any-of gate listed")
	}
}

// TestBreakGlassOverrideAuditedOncePerRequest: one HTTP request whose route gate and handler
// helpers all read the same deny writes one row; the next request writes its own, and a call
// with no request behind it writes one row each time.
func TestBreakGlassOverrideAuditedOncePerRequest(t *testing.T) {
	svc, db := overrideGateFixture(t)
	overrides := captureOverrides(svc)
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))

	router := chi.NewRouter()
	router.Use(OverrideMemoMiddleware)
	router.With(RequirePermission(svc, PermContainersDelete)).Get("/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		ok, err := svc.HasPermissionUnlessDenied(r.Context(), "user-1", "env-1", PermContainersDelete)
		if err != nil || !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !svc.GateOn(w, r, "env-1", PermContainersDelete) {
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	send := func() {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/stacks/web?env=env-1", nil)
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user-1", Username: "op"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req.WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	}
	send()
	if len(*overrides) != 1 {
		t.Fatalf("one request through the route gate and two handler checks wrote %d rows, want 1", len(*overrides))
	}
	send()
	if len(*overrides) != 2 {
		t.Fatalf("a second request must write its own row: %d rows, want 2", len(*overrides))
	}
	for i := 0; i < 2; i++ {
		if ok, err := svc.HasPermissionUnlessDenied(context.Background(), "user-1", "env-1", PermContainersDelete); err != nil || !ok {
			t.Fatalf("background check = %v, %v", ok, err)
		}
	}
	if len(*overrides) != 4 {
		t.Fatalf("calls with no request must each write a row: %d rows, want 4", len(*overrides))
	}
}
