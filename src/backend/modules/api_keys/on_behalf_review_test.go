// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

func (f *onBehalfFixture) allow(t *testing.T, caller string) {
	t.Helper()
	if rec := f.do(http.MethodPut, "/api/users/svc-1/api-keys/on-behalf", caller, ""); rec.Code != http.StatusOK {
		t.Fatalf("allow as %s: %d %s", caller, rec.Code, rec.Body.String())
	}
}

// auditDetails returns the details of the one row of action that mentions want, logged as a warning.
func (f *principalFixture) auditDetails(t *testing.T, action, want string) string {
	t.Helper()
	var details, severity string
	if err := f.db.QueryRow(`SELECT COALESCE(details, ''), severity FROM audit_logs WHERE action = ? AND details LIKE ?`, action, "%"+want+"%").Scan(&details, &severity); err != nil {
		t.Fatalf("audit row %s with %q: %v", action, want, err)
	}
	if severity != "warning" {
		t.Fatalf("%s severity %q, want warning", action, severity)
	}
	return details
}

// TestPrincipalKeyCannotBeRotatedOrEdited: the /api-keys routes ask for neither users.manage nor a
// step-up, so even a wildcard admin cannot obtain a new secret or lift a limit there.
func TestPrincipalKeyCannotBeRotatedOrEdited(t *testing.T) {
	f := newOnBehalfFixture(t)
	f.allow(t, "adm-both")
	key := f.mint(t, `{"name":"ha","scopes":["approvals.decide"],"allowedCidrs":["192.0.2.0/24"]}`)

	for _, c := range []struct{ op, method, path, body string }{
		{"rotate", http.MethodPost, "/api/api-keys/" + key.ID + "/rotate", ""},
		{"update", http.MethodPatch, "/api/api-keys/" + key.ID, `{"allowedCidrs":[]}`},
	} {
		rec := f.do(c.method, c.path, "adm-wild", c.body)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), string(ErrAPIKeyPrincipalImmutable)) {
			t.Fatalf("%s: %d %s, want 409 %s", c.op, rec.Code, rec.Body.String(), ErrAPIKeyPrincipalImmutable)
		}
		f.auditDetails(t, "api_key.principal_key_refused", "operation="+c.op)
	}
	if n := f.keyCount(t, "svc-1"); n != 1 {
		t.Fatalf("%d keys after the refusals, want 1", n)
	}
	got, err := f.keys.Get(context.Background(), key.ID)
	if err != nil || !got.IsActive || len(got.AllowedCIDRs) != 1 || !got.ServicePrincipal {
		t.Fatalf("key changed by a refused call: %+v (%v)", got, err)
	}
}

// TestReissuedPrincipalKeyIsNotVouchedFor: should a copy be made below the handler anyway, it
// carries no grant and does not authenticate.
func TestReissuedPrincipalKeyIsNotVouchedFor(t *testing.T) {
	f := newOnBehalfFixture(t)
	f.allow(t, "adm-both")
	key := f.mint(t, onBehalfBody)
	copied, err := f.keys.Rotate(context.Background(), &key.APIKey)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := f.bearer(copied.Key); code != http.StatusUnauthorized {
		t.Fatalf("rotated copy: %d, want 401", code)
	}
}

// TestOnBehalfIssuerMustHoldDecide: users.manage and api_keys.manage alone cannot hand out a vote
// the admin does not have; taking it away needs no such right.
func TestOnBehalfIssuerMustHoldDecide(t *testing.T) {
	f := newOnBehalfFixture(t)
	f.allow(t, "adm-both")
	if _, err := f.db.Exec(`DELETE FROM user_roles WHERE id = 'ur-appr-adm'`); err != nil {
		t.Fatal(err)
	}
	f.svc.InvalidateCache("adm-both")
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPut, "/api/users/svc-1/api-keys/on-behalf", ""},
		{http.MethodPost, "/api/users/svc-1/api-keys", onBehalfBody},
	} {
		if rec := f.do(c.method, c.path, "adm-both", c.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s without approvals.decide: %d, want 403", c.method, c.path, rec.Code)
		}
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("minted %d keys", n)
	}
	if rec := f.do(http.MethodDelete, "/api/users/svc-1/api-keys/on-behalf", "adm-both", ""); rec.Code != http.StatusOK {
		t.Fatalf("stop without approvals.decide: %d, want 200", rec.Code)
	}
}

// TestAllowingDoesNotReviveOlderKeys: a key from before the flag, and one bound to an earlier
// grant that is somehow still active, stay refused when the principal is allowed again.
func TestAllowingDoesNotReviveOlderKeys(t *testing.T) {
	f := newOnBehalfFixture(t)
	ctx := context.Background()
	legacy, err := f.keys.Create(ctx, "svc-1", &CreateAPIKeyInput{Name: "old", Scopes: []string{"approvals.decide"}})
	if err != nil {
		t.Fatal(err)
	}
	f.allow(t, "adm-both")
	if code, _ := f.bearer(legacy.Key); code != http.StatusUnauthorized {
		t.Fatalf("key from before the flag: %d, want 401", code)
	}
	first := f.mint(t, onBehalfBody)
	if code, _ := f.bearer(first.Key); code != http.StatusNoContent {
		t.Fatalf("key of the current grant: %d, want 204", code)
	}
	if _, err := f.keys.DisableOnBehalf(ctx, "svc-1"); err != nil {
		t.Fatal(err)
	}
	// The state a mint racing the clear would leave: active, bound to the grant that is gone.
	if _, err := f.db.Exec(`UPDATE api_keys SET is_active = 1 WHERE id = ?`, first.ID); err != nil {
		t.Fatal(err)
	}
	f.allow(t, "adm-both")
	if code, _ := f.bearer(first.Key); code != http.StatusUnauthorized {
		t.Fatalf("key of an earlier grant: %d, want 401", code)
	}
}

func TestCreateOnBehalfNeedsTheFlagInItsTransaction(t *testing.T) {
	f := newOnBehalfFixture(t)
	_, err := f.keys.CreateOnBehalf(context.Background(), "svc-1", "adm-both", &CreateAPIKeyInput{Name: "x", Scopes: []string{"approvals.decide"}})
	if !errors.Is(err, ErrOnBehalfNotFlagged) {
		t.Fatalf("mint without the flag: %v, want ErrOnBehalfNotFlagged", err)
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("minted %d keys", n)
	}
}

// TestIssuersOf covers the two kinds of vouched key and the unknown one, which must not read as
// "nobody issued it".
func TestIssuersOf(t *testing.T) {
	f := newOnBehalfFixture(t)
	ctx := context.Background()
	f.allow(t, "adm-wild")
	key := f.mint(t, onBehalfBody)
	got, err := f.keys.IssuersOf(ctx, key.ID)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"adm-both", "adm-wild"}) {
		t.Fatalf("on-behalf key issuers %v (%v), want the minter and the one who allowed it", got, err)
	}
	if got, err := f.keys.IssuersOf(ctx, "nope"); err == nil {
		t.Fatalf("unknown key: %v, want an error", got)
	}

	wf := newWorkloadFixture(t)
	if _, err := wf.db.Exec(`UPDATE api_key_trust_policies SET created_by = 'author', updated_by = 'editor' WHERE id = ?`, wf.policy.ID); err != nil {
		t.Fatal(err)
	}
	k, err := wf.svc.Create(ctx, wf.policy.PrincipalID, &CreateAPIKeyInput{Name: "ci"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wf.db.Exec(`UPDATE api_keys SET workload_policy_id = ? WHERE id = ?`, wf.policy.ID, k.ID); err != nil {
		t.Fatal(err)
	}
	got, err = wf.svc.IssuersOf(ctx, k.ID)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"author", "editor"}) {
		t.Fatalf("workload key issuers %v (%v), want the policy's author and last editor", got, err)
	}
}

func TestOnBehalfAuditNamesLimitsAndRefusedStepUps(t *testing.T) {
	f := newOnBehalfFixture(t)
	f.allow(t, "adm-both")
	f.mint(t, `{"name":"ha","scopes":["approvals.decide"],"allowedCidrs":["192.0.2.0/24"],"expiresAt":"2030-01-01T00:00:00Z"}`)
	d := f.auditDetails(t, "api_key.created_for_principal", "on_behalf=true")
	for _, want := range []string{"allowed_cidrs=192.0.2.0/24", "expires_at=2030-01-01T00:00:00Z", "environments="} {
		if !strings.Contains(d, want) {
			t.Errorf("create audit %q lacks %q", d, want)
		}
	}

	af := newPrincipalFixtureWithAuth(t)
	af.grantDecide(t, "adm-both")
	if rec := af.do(http.MethodPut, "/api/users/svc-1/api-keys/on-behalf", "adm-both", ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(i18n.ErrSudoRequired)) {
		t.Fatalf("allow without step-up: %d %s", rec.Code, rec.Body.String())
	}
	af.auditDetails(t, "api_key.on_behalf_refused", "operation=allow")
}

// TestPrincipalKeyCannotExchange: the child would not be vouched for, so the exchange says no.
func TestPrincipalKeyCannotExchange(t *testing.T) {
	f := newOnBehalfFixture(t)
	f.allow(t, "adm-both")
	key := f.mint(t, onBehalfBody)
	req := httptest.NewRequest(http.MethodPost, "/api/api-keys/exchange", strings.NewReader(`{}`))
	req.Header.Set("X-User", "svc-1")
	req.Header.Set("X-Key", key.ID)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrAPIKeyExchangeNotAllowed)) {
		t.Fatalf("exchange: %d %s, want 403 %s", rec.Code, rec.Body.String(), ErrAPIKeyExchangeNotAllowed)
	}
}
