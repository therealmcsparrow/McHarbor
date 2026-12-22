// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestPresetIsDerivedFromTheIssuer: the preset decides which claims pin an owner, so a client
// must not pick the weaker custom rules for GitHub's or GitLab.com's issuer.
func TestPresetIsDerivedFromTheIssuer(t *testing.T) {
	repoRule := []ClaimRule{{Claim: "repository", Pattern: "acme/app"}}
	cases := []struct {
		name, preset, issuer string
		rules                []ClaimRule
		want                 error
		wantPreset           string
	}{
		{"custom on GitHub refused", PresetCustom, GitHubIssuer, []ClaimRule{{Claim: "ref", Pattern: "acme/main"}}, ErrWorkloadPresetInvalid, ""},
		{"custom on GitHub enterprise refused", PresetCustom, GitHubIssuer + "/acme-ent", repoRule, ErrWorkloadPresetInvalid, ""},
		{"custom on gitlab.com refused", PresetCustom, GitLabIssuer, []ClaimRule{{Claim: "project_path", Pattern: "acme/infra"}}, ErrWorkloadPresetInvalid, ""},
		{"gitlab preset on GitHub refused", PresetGitLab, GitHubIssuer, []ClaimRule{{Claim: "project_path", Pattern: "acme/infra"}}, ErrWorkloadPresetInvalid, ""},
		{"empty preset on GitHub becomes github", "", GitHubIssuer, repoRule, nil, PresetGitHub},
		{"GitHub enterprise suffix is github", PresetGitHub, GitHubIssuer + "/acme-ent", repoRule, nil, PresetGitHub},
		{"empty preset on gitlab.com becomes gitlab", "", GitLabIssuer, []ClaimRule{{Claim: "project_path", Pattern: "acme/infra"}}, nil, PresetGitLab},
		{"self-managed GitLab keeps gitlab", PresetGitLab, "https://gitlab.acme.example", []ClaimRule{{Claim: "project_path", Pattern: "acme/infra"}}, nil, PresetGitLab},
	}
	for _, tc := range cases {
		in := TrustPolicyInput{Name: "p", IssuerPreset: tc.preset, Issuer: tc.issuer, Audience: "https://mcharbor.example", RoleIDs: []string{"r"}, ClaimRules: tc.rules}
		err := NormalizePolicyInput(&in)
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
		if tc.want == nil && (err != nil || in.IssuerPreset != tc.wantPreset) {
			t.Errorf("%s: preset %q err %v, want %q", tc.name, in.IssuerPreset, err, tc.wantPreset)
		}
	}
}

// TestCustomIssuerNeverPinsOnContextClaims: on a custom issuer the claim names are unknown, but
// the standard and CI-context claims never identify an owner however literal the pattern.
func TestCustomIssuerNeverPinsOnContextClaims(t *testing.T) {
	for _, claim := range []string{"iss", "aud", "ref", "ref_type", "ref_protected", "event_name", "environment", "jti", "iat", "exp", "nbf"} {
		in := TrustPolicyInput{Name: "p", IssuerPreset: PresetCustom, Issuer: "https://ci.example", Audience: "https://mcharbor.example",
			RoleIDs: []string{"r"}, ClaimRules: []ClaimRule{{Claim: claim, Pattern: "acme/main"}}}
		if err := NormalizePolicyInput(&in); !errors.Is(err, ErrWorkloadRulesUnbound) {
			t.Errorf("custom rule on %q: %v, want ErrWorkloadRulesUnbound", claim, err)
		}
	}
	in := TrustPolicyInput{Name: "p", IssuerPreset: PresetCustom, Issuer: "https://ci.example", Audience: "https://mcharbor.example",
		RoleIDs: []string{"r"}, ClaimRules: []ClaimRule{{Claim: "project", Pattern: "acme/app"}}}
	if err := NormalizePolicyInput(&in); err != nil {
		t.Fatalf("custom rule on an owner-like claim: %v", err)
	}
}

// TestGitHubSubMustNameTheOwner: under GitHub a sub rule pins only when its literal prefix names
// the owner in one of GitHub's subject forms.
func TestGitHubSubMustNameTheOwner(t *testing.T) {
	for pattern, pins := range map[string]bool{
		"repo:acme/*":                       true,
		"repo:acme/app:ref:refs/heads/main": true,
		"repository_owner:acme:*":           true,
		"repository_owner_id:12345:*":       true,
		"repository_owner_id:12345":         true,
		"x/*":                               false,
		"pull_request":                      false,
		"environment:prod":                  false,
		"repo:*":                            false,
		"repository_owner_id:12*":           false,
		"repository_owner:*":                false,
	} {
		in := TrustPolicyInput{Name: "p", IssuerPreset: PresetGitHub, Audience: "https://mcharbor.example", RoleIDs: []string{"r"},
			ClaimRules: []ClaimRule{{Claim: "sub", Pattern: pattern}}}
		err := NormalizePolicyInput(&in)
		if pins && err != nil {
			t.Errorf("sub %q: %v, want accepted", pattern, err)
		}
		if !pins && !errors.Is(err, ErrWorkloadRulesUnbound) {
			t.Errorf("sub %q: %v, want ErrWorkloadRulesUnbound", pattern, err)
		}
	}
}

// TestMintRefusesAPolicyChangedSinceItMatched: a policy edited between matching a token and
// minting its key must not mint under the old rules or grant.
func TestMintRefusesAPolicyChangedSinceItMatched(t *testing.T) {
	f := newWorkloadFixture(t)
	stale := *f.policy
	in := &TrustPolicyInput{Name: "deploy", Issuer: f.issuer.srv.URL, Audience: f.policy.Audience,
		ClaimRules: []ClaimRule{{Claim: "repository", Pattern: "acme/other"}}, RoleIDs: []string{"r-deploy"}}
	if err := NormalizePolicyInput(in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdatePolicy(context.Background(), f.policy.ID, "user-1", in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.mintWorkloadKey(context.Background(), &stale, 5, time.Now().UTC()); !errors.Is(err, ErrWorkloadNoPolicy) {
		t.Fatalf("mint from a stale policy copy: %v, want ErrWorkloadNoPolicy", err)
	}
}

// TestWorkloadPrincipalIsMarkedAndRefusedForHandMadeKeys: the principal carries the workload
// provider, and the per-principal key route refuses it, so its grant only ever reaches CI tokens.
func TestWorkloadPrincipalIsMarkedAndRefusedForHandMadeKeys(t *testing.T) {
	f, mux := workloadRouteFixture(t)
	var provider string
	if err := f.db.QueryRow(`SELECT auth_provider FROM users WHERE id = ?`, f.policy.PrincipalID).Scan(&provider); err != nil || provider != "workload" {
		t.Fatalf("workload principal auth_provider = %q (%v), want workload", provider, err)
	}
	if _, err := f.db.Exec(`INSERT INTO roles (id, name, permissions) VALUES ('r-both', 'r-both', '["users.manage","api_keys.manage","approvals.decide","stacks.manage","stacks.view"]')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-both', 'wl-admin', 'r-both', NULL)`); err != nil {
		t.Fatal(err)
	}
	rec := serve(mux, http.MethodPost, "/api/users/"+f.policy.PrincipalID+"/api-keys", "wl-admin", `{"name":"x","roleIds":["r-deploy"]}`)
	if rec.Code != http.StatusGone {
		t.Fatalf("hand-made key for a workload principal: %d %s, want 410", rec.Code, rec.Body.String())
	}
}

// sudoRouteFixture is workloadRouteFixture with the real auth service, so the step-up gate runs.
func sudoRouteFixture(t *testing.T) (*workloadFixture, http.Handler) {
	t.Helper()
	f := newWorkloadFixture(t)
	for _, stmt := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('wl-admin', 'wl-admin', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-wl', 'r-wl', '["api_keys.workload.manage","stacks.manage","stacks.view"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', 'wl-admin', 'r-wl', NULL)`,
	} {
		if _, err := f.db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	app := &router.AppDeps{
		DB: f.db, RBACService: rbac.NewService(f.db), AuditLog: audit.NewLogger(f.db, "test-secret"),
		AuthService: auth.NewService(f.db), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	h := NewHandler(app)
	h.jwks = f.jwks
	mux := chi.NewRouter()
	mux.Route("/api", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx := context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "wl-admin", Username: "wl-admin"})
				if key := r.Header.Get("X-Key"); key != "" {
					ctx = rbac.WithAPIKey(ctx, &rbac.APIKeyPrincipal{KeyID: key, RoleIDs: []string{"r-wl"}})
				}
				next.ServeHTTP(w, r.WithContext(ctx))
			})
		})
		mountRoutes(apispec.NewRouter(r, apispec.NewRegistry(), "/api", apispec.GroupProtected), app, h)
	})
	return f, mux
}

// TestPolicyChangesNeedASessionWithStepUp: an API key, a session without a step-up window, and a
// window for another scope are all refused; a live api_keys.workload_policy window is accepted.
func TestPolicyChangesNeedASessionWithStepUp(t *testing.T) {
	f, mux := sudoRouteFixture(t)
	body := `{"name":"ci","issuerPreset":"github","audience":"https://mcharbor.example","claimRules":[{"claim":"repository_owner_id","pattern":"42"}],"roleIds":["r-deploy"]}`
	call := func(method, path, cookie, key, b string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(b))
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: cookie})
		}
		if key != "" {
			req.Header.Set("X-Key", key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	key, err := f.svc.Create(context.Background(), "wl-admin", &CreateAPIKeyInput{Name: "admin-key", RoleIDs: []string{"r-wl"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
	}{
		{http.MethodPost, "/api/api-keys/workload-policies"},
		{http.MethodPut, "/api/api-keys/workload-policies/" + f.policy.ID},
		{http.MethodDelete, "/api/api-keys/workload-policies/" + f.policy.ID},
	} {
		if rec := call(c.method, c.path, "", key.ID, body); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrWorkloadNeedsSessionCode)) {
			t.Errorf("%s %s with an API key: %d %s, want 403 %s", c.method, c.path, rec.Code, rec.Body.String(), ErrWorkloadNeedsSessionCode)
		}
		if rec := call(c.method, c.path, "", "", body); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(i18n.ErrSudoRequired)) {
			t.Errorf("%s %s without a step-up window: %d %s, want 403 %s", c.method, c.path, rec.Code, rec.Body.String(), i18n.ErrSudoRequired)
		}
	}

	const cookie = "sess-cookie-1"
	expires := time.Now().UTC().Add(5 * time.Minute).Format(time.RFC3339)
	if _, err := f.db.Exec(`INSERT INTO sessions (id, user_id, expires_at) VALUES (?, 'wl-admin', ?)`, auth.SessionKey(cookie), expires); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO sudo_windows (id, session_id, user_id, scope, method, expires_at) VALUES ('w1', ?, 'wl-admin', ?, 'password', ?)`,
		auth.SessionKey(cookie), auth.SudoScopeSecretsReveal, expires); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, "/api/api-keys/workload-policies", cookie, "", body); rec.Code != http.StatusForbidden {
		t.Fatalf("a window for another scope: %d, want 403", rec.Code)
	}
	if _, err := f.db.Exec(`INSERT INTO sudo_windows (id, session_id, user_id, scope, method, expires_at) VALUES ('w2', ?, 'wl-admin', ?, 'password', ?)`,
		auth.SessionKey(cookie), auth.SudoScopeWorkloadPolicy, expires); err != nil {
		t.Fatal(err)
	}
	if rec := call(http.MethodPost, "/api/api-keys/workload-policies", cookie, "", body); rec.Code != http.StatusCreated {
		t.Fatalf("with a live window: %d %s, want 201", rec.Code, rec.Body.String())
	}
	rec := call(http.MethodGet, "/api/api-keys/workload-policies", cookie, "", "")
	var list struct {
		Data []TrustPolicy `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range list.Data {
		if p.Name == "ci" {
			found = true
			if p.CreatedByUsername != "wl-admin" {
				t.Fatalf("created_by username %q, want wl-admin", p.CreatedByUsername)
			}
		}
	}
	if !found {
		t.Fatal("the created policy is not listed")
	}
}

// TestPolicyAudienceDefaultsToTheInstanceAddress: an empty audience becomes this instance's
// address as the admin reaches it, and the options route reports that value for the form.
func TestPolicyAudienceDefaultsToTheInstanceAddress(t *testing.T) {
	_, mux := workloadRouteFixture(t)
	rec := serve(mux, http.MethodPost, "/api/api-keys/workload-policies", "wl-admin",
		`{"name":"ci","issuerPreset":"github","claimRules":[{"claim":"repository_owner_id","pattern":"42"}],"roleIds":["r-deploy"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Data TrustPolicy `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Data.Audience != "http://example.com" {
		t.Fatalf("audience %q (%v), want the request's base URL http://example.com", created.Data.Audience, err)
	}
	rec = serve(mux, http.MethodGet, "/api/api-keys/workload-policies/options", "wl-admin", "")
	var opts struct {
		Data PolicyOptions `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &opts); err != nil || opts.Data.DefaultAudience != "http://example.com" {
		t.Fatalf("options default audience %q (%v)", opts.Data.DefaultAudience, err)
	}
}

// TestVerifiedTokenMatchingNoPolicyIsAudited: a token whose signature verified but that no policy
// accepts leaves a warning audit row with its claims, never the token; an unknown issuer is
// answered with the same 401 as a bad signature.
func TestVerifiedTokenMatchingNoPolicyIsAudited(t *testing.T) {
	f, mux := workloadRouteFixture(t)
	token := f.issuer.token(t, map[string]any{"repository": "evil/app"})
	rec := serve(mux, http.MethodPost, "/api/auth/workload/exchange", "", `{"token":"`+token+`"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unmatched token: %d %s, want 403", rec.Code, rec.Body.String())
	}
	var details string
	if err := f.db.QueryRow(`SELECT details FROM audit_logs WHERE action = 'apikey.workload_exchange_refused'`).Scan(&details); err != nil {
		t.Fatalf("refusal audit row: %v", err)
	}
	if !strings.Contains(details, "repository=evil/app") || strings.Contains(details, token) || strings.Contains(details, strings.Split(token, ".")[2]) {
		t.Fatalf("refusal audit %q: want the claims, never the token", details)
	}
	other := newCIIssuer(t)
	unknown := serve(mux, http.MethodPost, "/api/auth/workload/exchange", "", `{"token":"`+other.token(t, nil)+`"}`)
	garbage := serve(mux, http.MethodPost, "/api/auth/workload/exchange", "", `{"token":"a.b.c"}`)
	if unknown.Code != http.StatusUnauthorized || !strings.Contains(unknown.Body.String(), string(ErrWorkloadTokenInvalidCode)) ||
		garbage.Code != unknown.Code {
		t.Fatalf("unknown issuer %d %s vs bad token %d: want the same 401 %s", unknown.Code, unknown.Body.String(), garbage.Code, ErrWorkloadTokenInvalidCode)
	}
}

// TestWorkloadKeyCannotExchange: a key a trust policy minted is refused by /api-keys/exchange
// before anything else is read.
func TestWorkloadKeyCannotExchange(t *testing.T) {
	f := newWorkloadFixture(t)
	out, err := f.exchange(f.issuer.token(t, nil), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	h := exchangeHandler(f.db)
	rec := httptest.NewRecorder()
	h.HandleExchange(rec, exchangeRequest(`not json at all`, &rbac.APIKeyPrincipal{KeyID: out.Result.ID}))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrAPIKeyExchangeNotAllowed)) {
		t.Fatalf("workload key exchange: %d %s, want 403 %s", rec.Code, rec.Body.String(), ErrAPIKeyExchangeNotAllowed)
	}
}

// TestPolicyIssuerIsComparedExactly: a stored issuer that differs only in case (which a
// case-insensitive collation would return) never verifies a token.
func TestPolicyIssuerIsComparedExactly(t *testing.T) {
	got := exactIssuer([]TrustPolicy{{ID: "a", Issuer: "https://CI.example"}, {ID: "b", Issuer: "https://ci.example"}}, "https://ci.example")
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("exactIssuer = %+v, want only the byte-equal policy", got)
	}
}

// TestPolicyMaxTokenAgeIsBoundedAndDefaulted: 60 minutes unless set, settable up to the 360-minute
// cap for long GitLab jobs, and nothing outside 1 to 360 is stored.
func TestPolicyMaxTokenAgeIsBoundedAndDefaulted(t *testing.T) {
	base := func(age int) TrustPolicyInput {
		return TrustPolicyInput{Name: "p", IssuerPreset: PresetGitLab, Audience: "https://mcharbor.example", RoleIDs: []string{"r"},
			ClaimRules: []ClaimRule{{Claim: "project_id", Pattern: "42"}}, MaxTokenAgeMinutes: age}
	}
	in := base(0)
	if err := NormalizePolicyInput(&in); err != nil || in.MaxTokenAgeMinutes != 60 {
		t.Fatalf("default: %d %v, want 60", in.MaxTokenAgeMinutes, err)
	}
	for _, ok := range []int{1, 240, 360} {
		in := base(ok)
		if err := NormalizePolicyInput(&in); err != nil || in.MaxTokenAgeMinutes != ok {
			t.Errorf("%d minutes: %v", ok, err)
		}
	}
	for _, bad := range []int{-1, 361, 1440} {
		in := base(bad)
		if err := NormalizePolicyInput(&in); !errors.Is(err, ErrWorkloadMaxAgeInvalid) {
			t.Errorf("%d minutes: %v, want ErrWorkloadMaxAgeInvalid", bad, err)
		}
	}
}

// TestTokenOlderThanThePolicyLimitIsRefused: the iat age limit is the matching policy's, so a
// 90-minute-old token is refused under the default 60 and accepted once the policy allows 120.
func TestTokenOlderThanThePolicyLimitIsRefused(t *testing.T) {
	f := newWorkloadFixture(t)
	old := func() string {
		return f.issuer.token(t, map[string]any{"iat": time.Now().Add(-90 * time.Minute).Unix(), "nbf": nil})
	}
	if _, err := f.exchange(old(), "", 0); !errors.Is(err, ErrWorkloadTokenExpired) {
		t.Fatalf("90-minute-old token under the default limit: %v, want ErrWorkloadTokenExpired", err)
	}
	in := &TrustPolicyInput{Name: "deploy", Issuer: f.issuer.srv.URL, Audience: "mcharbor", ClaimRules: f.policy.ClaimRules,
		RoleIDs: []string{"r-deploy"}, EnvironmentIDs: []string{"env-a"}, TTLMinutes: 20, MaxTokenAgeMinutes: 120}
	if err := NormalizePolicyInput(in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdatePolicy(context.Background(), f.policy.ID, "user-1", in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exchange(old(), "", 0); err != nil {
		t.Fatalf("90-minute-old token under a 120-minute limit: %v, want accepted", err)
	}
}
