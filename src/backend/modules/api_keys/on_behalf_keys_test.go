// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// onBehalfFixture is the principal fixture with svc-1 also holding the approvals permissions an
// on-behalf key needs, plus a Bearer runner with this module's checks registered.
type onBehalfFixture struct {
	*principalFixture
	keys *Service
	reg  *rbac.APIKeyAdmissionRegistry
}

func newOnBehalfFixture(t *testing.T) *onBehalfFixture {
	t.Helper()
	f := newPrincipalFixture(t)
	for _, stmt := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('r-appr', 'r-appr', '["approvals.view","approvals.decide"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-appr', 'svc-1', 'r-appr', NULL)`,
	} {
		if _, err := f.db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	f.grantDecide(t, "adm-both")
	keys := NewService(f.db, rbac.NewService(f.db))
	reg := rbac.NewAPIKeyAdmissionRegistry()
	if err := reg.Register(admissionName, keys.Admission(func(*http.Request) string { return "192.0.2.1" })); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterWorkloadCheck(workloadCheckName, keys.VouchServicePrincipalKey); err != nil {
		t.Fatal(err)
	}
	return &onBehalfFixture{principalFixture: f, keys: keys, reg: reg}
}

// bearer runs one request with key through the core API key middleware and reports the status
// and who it acted as.
func (f *onBehalfFixture) bearer(key string) (int, string) {
	var who string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := auth.UserFromContext(r.Context()); u != nil {
			who = u.ID
		}
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/approvals", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	rec := httptest.NewRecorder()
	rbac.APIKeyMiddleware(f.db, auth.NewService(f.db), nil, f.reg)(next).ServeHTTP(rec, req)
	return rec.Code, who
}

func (f *onBehalfFixture) mint(t *testing.T, body string) CreateAPIKeyResult {
	t.Helper()
	rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-both", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint %s: %d %s, want 201", body, rec.Code, rec.Body.String())
	}
	var env struct {
		Data CreateAPIKeyResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data
}

const onBehalfBody = `{"name":"home-assistant","scopes":["approvals.view","approvals.decide"]}`

// TestOnBehalfKeyIsAdmittedOnlyWhileThePrincipalIsFlagged is the lifecycle: creation is retired
// for an unflagged principal; flagging is audited at warning; the minted key authenticates as the
// principal; clearing the flag stops it on the very next request and revokes it.
func TestOnBehalfKeyIsAdmittedOnlyWhileThePrincipalIsFlagged(t *testing.T) {
	f := newOnBehalfFixture(t)
	if rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-both", onBehalfBody); rec.Code != http.StatusGone {
		t.Fatalf("create before the flag: %d, want 410", rec.Code)
	}
	if rec := f.do(http.MethodPut, "/api/users/svc-1/api-keys/on-behalf", "adm-keys", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("flag without users.manage: %d, want 403", rec.Code)
	}
	rec := f.do(http.MethodPut, "/api/users/svc-1/api-keys/on-behalf", "adm-both", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("flag: %d %s", rec.Code, rec.Body.String())
	}
	var severity string
	if err := f.db.QueryRow(`SELECT severity FROM audit_logs WHERE action = 'api_key.on_behalf_enabled'`).Scan(&severity); err != nil || severity != "warning" {
		t.Fatalf("flag audit severity %q (%v), want warning", severity, err)
	}

	key := f.mint(t, onBehalfBody)
	if code, who := f.bearer(key.Key); code != http.StatusNoContent || who != "svc-1" {
		t.Fatalf("on-behalf key of a flagged principal: %d as %q, want 204 as svc-1", code, who)
	}

	if rec := f.do(http.MethodDelete, "/api/users/svc-1/api-keys/on-behalf", "adm-both", ""); rec.Code != http.StatusOK {
		t.Fatalf("clear flag: %d %s", rec.Code, rec.Body.String())
	}
	if code, _ := f.bearer(key.Key); code != http.StatusUnauthorized {
		t.Fatalf("key after the flag was cleared: %d, want 401", code)
	}
	var active int
	if err := f.db.QueryRow(`SELECT is_active FROM api_keys WHERE id = ?`, key.ID).Scan(&active); err != nil || active != 0 {
		t.Fatalf("key is_active=%d (%v) after the flag was cleared, want revoked", active, err)
	}
	if rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-both", onBehalfBody); rec.Code != http.StatusGone {
		t.Fatalf("create after the flag was cleared: %d, want 410", rec.Code)
	}
}

// TestUnflaggedPrincipalKeyIsRefused: a key a service principal holds from before, scoped exactly
// like an on-behalf key, still does not authenticate while the principal is not flagged.
func TestUnflaggedPrincipalKeyIsRefused(t *testing.T) {
	f := newOnBehalfFixture(t)
	legacy, err := f.keys.Create(context.Background(), "svc-1", &CreateAPIKeyInput{Name: "old", Scopes: []string{"approvals.decide"}})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := f.bearer(legacy.Key); code != http.StatusUnauthorized {
		t.Fatalf("key of an unflagged principal: %d, want 401", code)
	}
}

// TestOnBehalfKeyCannotBeBroader: creation refuses roles, the wildcard and any scope off the
// allow-list; a key widened afterwards (an extra scope or a role) stops authenticating.
func TestOnBehalfKeyCannotBeBroader(t *testing.T) {
	f := newOnBehalfFixture(t)
	if rec := f.do(http.MethodPut, "/api/users/svc-1/api-keys/on-behalf", "adm-both", ""); rec.Code != http.StatusOK {
		t.Fatalf("flag: %d", rec.Code)
	}
	for _, body := range []string{
		`{"name":"x","scopes":["approvals.decide","containers.view"]}`,
		`{"name":"x","scopes":["*"]}`,
		`{"name":"x","roleIds":["r-appr"]}`,
		`{"name":"x","roleIds":["r-appr"],"scopes":["approvals.decide"]}`,
		`{"name":"x"}`,
	} {
		rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-both", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), string(ErrOnBehalfGrantCode)) {
			t.Errorf("%s: %d %s, want 400 %s", body, rec.Code, rec.Body.String(), ErrOnBehalfGrantCode)
		}
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("a broader request minted %d keys", n)
	}
	// A principal without approvals.view cannot be given it either: the key is an intersection.
	if _, err := f.db.Exec(`UPDATE roles SET permissions = '["approvals.decide"]' WHERE id = 'r-appr'`); err != nil {
		t.Fatal(err)
	}
	f.svc.InvalidateCache("svc-1")
	// (This test binary does not link the approvals module, so the code is grant_invalid here and
	// grant_exceeds_caller in the server; either way nothing is minted.)
	if rec := f.do(http.MethodPost, "/api/users/svc-1/api-keys", "adm-both", onBehalfBody); rec.Code != http.StatusBadRequest {
		t.Fatalf("scope the principal lacks: %d %s, want 400", rec.Code, rec.Body.String())
	}
	if n := f.keyCount(t, "svc-1"); n != 0 {
		t.Fatalf("a scope the principal lacks minted %d keys", n)
	}

	key := f.mint(t, `{"name":"ha","scopes":["approvals.decide"]}`)
	if code, _ := f.bearer(key.Key); code != http.StatusNoContent {
		t.Fatalf("narrow key: %d, want 204", code)
	}
	if _, err := f.db.Exec(`UPDATE api_keys SET scopes = '["approvals.decide","containers.view"]' WHERE id = ?`, key.ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.bearer(key.Key); code != http.StatusUnauthorized {
		t.Fatalf("key widened by a scope: %d, want 401", code)
	}
	if _, err := f.db.Exec(`UPDATE api_keys SET scopes = '["approvals.decide"]' WHERE id = ?`, key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO api_key_roles (id, api_key_id, role_id) VALUES ('akr1', ?, 'r-svc')`, key.ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.bearer(key.Key); code != http.StatusUnauthorized {
		t.Fatalf("key widened by a role: %d, want 401", code)
	}
}

// TestWorkloadPrincipalCannotBeFlagged: a trust policy's principal holds a CI grant and its keys
// come only from CI tokens, so it is refused the flag by the service and the route.
func TestWorkloadPrincipalCannotBeFlagged(t *testing.T) {
	wf := newWorkloadFixture(t)
	if _, err := wf.svc.EnableOnBehalf(context.Background(), wf.policy.PrincipalID, "user-1"); !errors.Is(err, ErrOnBehalfWorkloadPrincipal) {
		t.Fatalf("flagging a workload principal: %v, want ErrOnBehalfWorkloadPrincipal", err)
	}
	var n int
	if err := wf.db.QueryRow(`SELECT COUNT(*) FROM api_key_on_behalf_principals`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("flag rows %d (%v), want 0", n, err)
	}
	// Even a flag row written by hand does not make a workload principal's hand-made key count.
	if _, err := wf.db.Exec(`INSERT INTO api_key_on_behalf_principals (id) VALUES (?)`, wf.policy.PrincipalID); err != nil {
		t.Fatal(err)
	}
	k, err := wf.svc.Create(context.Background(), wf.policy.PrincipalID, &CreateAPIKeyInput{Name: "x", Scopes: []string{"approvals.decide"}})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := wf.svc.VouchServicePrincipalKey(context.Background(), k.ID, wf.policy.PrincipalID); err != nil || ok {
		t.Fatalf("vouch for a workload principal's hand-made key: %v %v, want no", ok, err)
	}
}

// TestOnBehalfRoutesNeedASessionWithStepUp: with the real auth service, flagging and minting refuse
// an API key and a session without an api_keys.on_behalf step-up window.
func TestOnBehalfRoutesNeedASessionWithStepUp(t *testing.T) {
	f := newPrincipalFixtureWithAuth(t)
	f.grantDecide(t, "adm-both")
	for _, c := range []struct{ method, path string }{
		{http.MethodPut, "/api/users/svc-1/api-keys/on-behalf"},
		{http.MethodDelete, "/api/users/svc-1/api-keys/on-behalf"},
	} {
		rec := f.do(c.method, c.path, "adm-both", "")
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(i18n.ErrSudoRequired)) {
			t.Errorf("%s %s without step-up: %d %s, want 403 %s", c.method, c.path, rec.Code, rec.Body.String(), i18n.ErrSudoRequired)
		}
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set("X-User", "adm-both")
		req.Header.Set("X-Key", "k-1")
		rec = httptest.NewRecorder()
		f.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrOnBehalfSessionCode)) {
			t.Errorf("%s %s with an API key: %d %s, want 403 %s", c.method, c.path, rec.Code, rec.Body.String(), ErrOnBehalfSessionCode)
		}
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM api_key_on_behalf_principals`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("flag rows %d (%v), want 0", n, err)
	}
}
