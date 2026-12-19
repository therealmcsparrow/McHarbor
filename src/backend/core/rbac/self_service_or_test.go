// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// permNarrow stands in for a module's own narrow self-service key.
const permNarrow Permission = "widgets.run_own"

func callSelfGate(t *testing.T, mw func(http.Handler) http.Handler, path string, key *APIKeyPrincipal) int {
	t.Helper()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodPost, path, nil)
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user-1", Username: "op"})
	if key != nil {
		ctx = WithAPIKey(ctx, key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	return rec.Code
}

// TestRequireSelfServiceOrAcceptsTheNarrowKey: a session passes, a key passes with
// either account.self.manage or the narrow key, any other key is refused.
func TestRequireSelfServiceOrAcceptsTheNarrowKey(t *testing.T) {
	svc := NewService(nil)
	gate := RequireSelfServiceOr(svc, permNarrow)
	cases := []struct {
		name string
		key  *APIKeyPrincipal
		want int
	}{
		{"session", nil, http.StatusOK},
		{"key with only the narrow key", &APIKeyPrincipal{KeyID: "k1", Scopes: []Permission{permNarrow}}, http.StatusOK},
		{"key with account.self.manage (backwards compatible)", &APIKeyPrincipal{KeyID: "k2", Scopes: []Permission{PermAccountSelfManage}}, http.StatusOK},
		{"key with both", &APIKeyPrincipal{KeyID: "k3", Scopes: []Permission{PermAccountSelfManage, permNarrow}}, http.StatusOK},
		{"key with an unrelated permission", &APIKeyPrincipal{KeyID: "k4", Scopes: []Permission{PermContainersView}}, http.StatusForbidden},
		{"key with no scopes", &APIKeyPrincipal{KeyID: "k5"}, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := callSelfGate(t, gate, "/api/approvals/a1/execute", c.key); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
}

// TestRequireSelfServiceOrHonoursDenyOnEitherKey: a live per-user deny on
// account.self.manage or on the narrow key refuses an API key on these routes. A
// session needs no key, so it behaves as RequireSelfService does and is not refused.
// The denial is recorded against the key that was denied.
func TestRequireSelfServiceOrHonoursDenyOnEitherKey(t *testing.T) {
	for _, denied := range []Permission{PermAccountSelfManage, permNarrow} {
		t.Run("deny "+string(denied), func(t *testing.T) {
			svc, db := overrideGateFixture(t)
			addOverride(t, db, "o1", denied, "deny", "", "", "")
			var recorded []Permission
			svc.deniedAudit = func(_ *http.Request, _ *auth.User, perm Permission, _ string) { recorded = append(recorded, perm) }
			gate := RequireSelfServiceOr(svc, permNarrow)
			if got := callSelfGate(t, gate, "/x", nil); got != http.StatusOK {
				t.Fatalf("session: got %d, want 200", got)
			}
			key := &APIKeyPrincipal{KeyID: "k", Scopes: []Permission{PermAccountSelfManage, permNarrow}}
			if got := callSelfGate(t, gate, "/x", key); got != http.StatusForbidden {
				t.Fatalf("key: got %d, want 403", got)
			}
			if len(recorded) != 1 || recorded[0] != denied {
				t.Fatalf("recorded %v, want [%s]", recorded, denied)
			}
		})
	}
	t.Run("a deny on either key refuses a key that holds only the other", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", permNarrow, "deny", "", "", "")
		key := &APIKeyPrincipal{KeyID: "k", Scopes: []Permission{PermAccountSelfManage}}
		if got := callSelfGate(t, RequireSelfServiceOr(svc, permNarrow), "/x", key); got != http.StatusForbidden {
			t.Fatalf("got %d, want 403", got)
		}
	})
	t.Run("grant override opens nothing", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", permNarrow, "grant", "", "", "")
		key := &APIKeyPrincipal{KeyID: "k", Scopes: []Permission{PermContainersView}}
		if got := callSelfGate(t, RequireSelfServiceOr(svc, permNarrow), "/x", key); got != http.StatusForbidden {
			t.Fatalf("got %d, want 403", got)
		}
	})
}

// TestNarrowKeyDoesNotOpenTheOtherSelfServiceRoutes: a key that holds only the
// narrow permission stays out of profile, MFA and sudo, which keep RequireSelfService.
func TestNarrowKeyDoesNotOpenTheOtherSelfServiceRoutes(t *testing.T) {
	svc := NewService(nil)
	narrowOnly := &APIKeyPrincipal{KeyID: "k", Scopes: []Permission{permNarrow}}
	for _, path := range []string{"/api/auth/profile", "/api/mfa/enroll/begin", "/api/mfa/enroll/confirm", "/api/auth/sudo", "/api/auth/elevations"} {
		t.Run(path, func(t *testing.T) {
			if got := callSelfGate(t, RequireSelfService(svc), path, narrowOnly); got != http.StatusForbidden {
				t.Fatalf("got %d, want 403", got)
			}
		})
	}
}

// TestRequireSelfServiceOrIsInTheSpec: the generated spec lists both keys as
// alternatives, so a consumer sees that either one lets a key through.
func TestRequireSelfServiceOrIsInTheSpec(t *testing.T) {
	reqs := ProbeChain(RequireSelfServiceOr(NewService(nil), permNarrow))
	if len(reqs) != 1 || reqs[0].Scope != ScopeAccount || !reqs[0].Any ||
		len(reqs[0].Keys) != 2 || reqs[0].Keys[0] != PermAccountSelfManage || reqs[0].Keys[1] != permNarrow {
		t.Fatalf("spec requirement = %+v, want any of account.self.manage + narrow key at account scope", reqs)
	}
}
