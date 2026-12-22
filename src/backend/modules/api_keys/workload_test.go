// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/modules/api_keys/workloadjwt"
)

// ciIssuer is a TLS OIDC issuer that signs tokens with one RSA key.
type ciIssuer struct {
	srv *httptest.Server
	key *rsa.PrivateKey
}

func newCIIssuer(t *testing.T) *ciIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	c := &ciIssuer{key: key}
	enc := base64.RawURLEncoding.EncodeToString
	c.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body any
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			body = map[string]string{"issuer": c.srv.URL, "jwks_uri": c.srv.URL + "/keys"}
		case "/keys":
			body = map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "k1", "n": enc(key.N.Bytes()), "e": enc(big.NewInt(int64(key.E)).Bytes())}}}
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Errorf("issuer: %v", err)
		}
	}))
	t.Cleanup(c.srv.Close)
	return c
}

// token signs claims over the defaults of a GitHub Actions token for acme/app on main.
func (c *ciIssuer) token(t *testing.T, overrides map[string]any) string {
	t.Helper()
	now := time.Now().UTC()
	claims := map[string]any{
		"iss": c.srv.URL, "aud": "mcharbor", "sub": "repo:acme/app:ref:refs/heads/main",
		"repository": "acme/app", "ref": "refs/heads/main", "jti": "jti-" + randomID(t),
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
	for k, v := range overrides {
		claims[k] = v
	}
	enc := base64.RawURLEncoding.EncodeToString
	hj, err := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	if err != nil {
		t.Fatal(err)
	}
	cj, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	input := enc(hj) + "." + enc(cj)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + enc(sig)
}

func randomID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// workloadFixture holds the service, a CI issuer and a policy trusting acme/* on main.
type workloadFixture struct {
	db     *sql.DB
	svc    *Service
	issuer *ciIssuer
	jwks   *workloadjwt.JWKSCache
	policy *TrustPolicy
}

func newWorkloadFixture(t *testing.T) *workloadFixture {
	t.Helper()
	database, svc := exchangeFixture(t)
	issuer := newCIIssuer(t)
	f := &workloadFixture{db: database, svc: svc, issuer: issuer, jwks: workloadjwt.NewJWKSCache(issuer.srv.Client())}
	f.policy = f.createPolicy(t, "deploy", []ClaimRule{{Claim: "repository", Pattern: "acme/*"}, {Claim: "ref", Pattern: "refs/heads/main"}})
	return f
}

func (f *workloadFixture) createPolicy(t *testing.T, name string, rules []ClaimRule) *TrustPolicy {
	t.Helper()
	in := &TrustPolicyInput{Name: name, Issuer: f.issuer.srv.URL, Audience: "mcharbor", ClaimRules: rules, RoleIDs: []string{"r-deploy"}, EnvironmentIDs: []string{"env-a"}, TTLMinutes: 20}
	if err := NormalizePolicyInput(in); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	p, err := f.svc.CreatePolicy(context.Background(), "user-1", in)
	if err != nil {
		t.Fatalf("CreatePolicy: %v", err)
	}
	return p
}

func (f *workloadFixture) exchange(token, policy string, ttl int) (*WorkloadExchangeOutcome, error) {
	return f.svc.WorkloadExchange(context.Background(), f.jwks, &WorkloadExchangeInput{Token: token, Policy: policy, TTLMinutes: ttl}, time.Now().UTC())
}

// TestWorkloadExchangeMintsAPolicyBoundKeyOnce is the exchange contract: a matching token mints an
// ephemeral key owned by the policy's service principal with the policy's fence and lifetime, the
// same token is refused the second time, and the audit summary carries claims but no token.
func TestWorkloadExchangeMintsAPolicyBoundKeyOnce(t *testing.T) {
	f := newWorkloadFixture(t)
	token := f.issuer.token(t, nil)

	out, err := f.exchange(token, "", 0)
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	key := out.Result
	if !key.Ephemeral || key.UserID != f.policy.PrincipalID || key.ParentID != nil || !strings.HasPrefix(key.Key, keyPrefix) {
		t.Fatalf("minted key %+v: want ephemeral, owned by %s, no parent", key.APIKey, f.policy.PrincipalID)
	}
	if len(key.EnvironmentIDs) != 1 || key.EnvironmentIDs[0] != "env-a" || len(key.Roles) != 1 || key.Roles[0].ID != "r-deploy" {
		t.Fatalf("grant = envs %v roles %v, want the policy's", key.EnvironmentIDs, key.Roles)
	}
	created, err := time.Parse(time.RFC3339, key.CreatedAt)
	if err != nil {
		t.Fatal(err)
	}
	expires, err := time.Parse(time.RFC3339, *key.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if got := expires.Sub(created); got != 20*time.Minute {
		t.Fatalf("lifetime %s, want the policy's 20m", got)
	}
	var policyID string
	if err := f.db.QueryRow(`SELECT workload_policy_id FROM api_keys WHERE id = ?`, key.ID).Scan(&policyID); err != nil || policyID != f.policy.ID {
		t.Fatalf("workload_policy_id = %q (%v), want %s", policyID, err, f.policy.ID)
	}
	if strings.Contains(out.ClaimSummary, token) || strings.Contains(out.ClaimSummary, strings.Split(token, ".")[2]) ||
		!strings.Contains(out.ClaimSummary, "repository=acme/app") || !strings.Contains(out.ClaimSummary, "policy="+f.policy.ID) {
		t.Fatalf("claim summary %q: want claims and policy, never the token", out.ClaimSummary)
	}

	if _, err := f.exchange(token, "", 0); !errors.Is(err, ErrWorkloadReplay) {
		t.Fatalf("second exchange of one token: %v, want ErrWorkloadReplay", err)
	}
}

// TestWorkloadExchangeRefusals covers each way a token or request is turned away.
func TestWorkloadExchangeRefusals(t *testing.T) {
	f := newWorkloadFixture(t)
	other := newCIIssuer(t)
	cases := []struct {
		name   string
		token  string
		policy string
		ttl    int
		want   error
	}{
		{"other repository owner", f.issuer.token(t, map[string]any{"repository": "evil/app"}), "", 0, ErrWorkloadNoPolicy},
		{"other branch", f.issuer.token(t, map[string]any{"ref": "refs/heads/dev"}), "", 0, ErrWorkloadNoPolicy},
		{"wrong audience", f.issuer.token(t, map[string]any{"aud": "someone-else"}), "", 0, ErrWorkloadNoPolicy},
		{"missing rule claim", f.issuer.token(t, map[string]any{"repository": nil}), "", 0, ErrWorkloadNoPolicy},
		{"issuer no policy trusts reads as a bad token", other.token(t, nil), "", 0, ErrWorkloadTokenInvalid},
		{"expired", f.issuer.token(t, map[string]any{"exp": time.Now().Add(-5 * time.Minute).Unix()}), "", 0, ErrWorkloadTokenExpired},
		{"garbage", "not-a-token", "", 0, ErrWorkloadTokenInvalid},
		{"ttl beyond the policy", f.issuer.token(t, nil), "", 21, ErrWorkloadTTL},
		{"named policy that does not match", f.issuer.token(t, nil), "nope", 0, ErrWorkloadNoPolicy},
	}
	for _, tc := range cases {
		if _, err := f.exchange(tc.token, tc.policy, tc.ttl); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM api_keys WHERE workload_policy_id IS NOT NULL`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("refused exchanges minted %d keys (%v)", n, err)
	}
}

// TestWorkloadExchangeAmbiguityNeedsANamedPolicy: two policies accepting one token is a refusal
// until the caller names one.
func TestWorkloadExchangeAmbiguityNeedsANamedPolicy(t *testing.T) {
	f := newWorkloadFixture(t)
	f.createPolicy(t, "deploy-main", []ClaimRule{{Claim: "sub", Pattern: "repo:acme/app:*"}})
	if _, err := f.exchange(f.issuer.token(t, nil), "", 0); !errors.Is(err, ErrWorkloadAmbiguous) {
		t.Fatalf("two matching policies: %v, want ErrWorkloadAmbiguous", err)
	}
	out, err := f.exchange(f.issuer.token(t, nil), "deploy-main", 5)
	if err != nil || out.Policy.Name != "deploy-main" {
		t.Fatalf("named policy: %+v %v", out, err)
	}
}

// TestWorkloadKeyIsTheOnlyServicePrincipalKeyThatAuthenticates runs real Bearer requests through
// the core middleware with this module's checks registered: the minted key authenticates as the
// policy's principal; an ordinary key of that same principal does not; disabling or deleting the
// policy stops its keys at once.
func TestWorkloadKeyIsTheOnlyServicePrincipalKeyThatAuthenticates(t *testing.T) {
	f := newWorkloadFixture(t)
	out, err := f.exchange(f.issuer.token(t, nil), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := f.svc.Create(context.Background(), f.policy.PrincipalID, &CreateAPIKeyInput{Name: "hand-made", RoleIDs: []string{"r-deploy"}})
	if err != nil {
		t.Fatal(err)
	}
	reg := rbac.NewAPIKeyAdmissionRegistry()
	if err := reg.Register(admissionName, f.svc.Admission(func(*http.Request) string { return "192.0.2.1" })); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterWorkloadCheck(workloadCheckName, f.svc.IsWorkloadKey); err != nil {
		t.Fatal(err)
	}
	call := func(key string) (int, string) {
		var who string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u := auth.UserFromContext(r.Context()); u != nil {
				who = u.ID
			}
			w.WriteHeader(http.StatusNoContent)
		})
		req := httptest.NewRequest(http.MethodGet, "/api/stacks", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		rbac.APIKeyMiddleware(f.db, auth.NewService(f.db), nil, reg)(next).ServeHTTP(rec, req)
		return rec.Code, who
	}

	if code, who := call(out.Result.Key); code != http.StatusNoContent || who != f.policy.PrincipalID {
		t.Fatalf("workload key: %d as %q, want 204 as %s", code, who, f.policy.PrincipalID)
	}
	if code, _ := call(ordinary.Key); code != http.StatusUnauthorized {
		t.Fatalf("ordinary key of the workload principal: %d, want 401", code)
	}

	disabled := false
	in := &TrustPolicyInput{Name: "deploy", Issuer: f.issuer.srv.URL, Audience: "mcharbor", ClaimRules: f.policy.ClaimRules, RoleIDs: []string{"r-deploy"}, Enabled: &disabled}
	if err := NormalizePolicyInput(in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdatePolicy(context.Background(), f.policy.ID, "user-1", in); err != nil {
		t.Fatal(err)
	}
	if code, _ := call(out.Result.Key); code != http.StatusUnauthorized {
		t.Fatalf("key of a disabled policy: %d, want 401", code)
	}
	if _, err := f.exchange(f.issuer.token(t, nil), "", 0); !errors.Is(err, ErrWorkloadTokenInvalid) {
		t.Fatalf("exchange against a disabled policy: %v, want ErrWorkloadTokenInvalid", err)
	}

	f2 := newWorkloadFixture(t)
	out2, err := f2.exchange(f2.issuer.token(t, nil), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f2.svc.DeletePolicy(context.Background(), f2.policy.ID); err != nil {
		t.Fatal(err)
	}
	ok, err := f2.svc.IsWorkloadKey(context.Background(), out2.Result.ID, f2.policy.PrincipalID)
	if err != nil || ok {
		t.Fatalf("key of a deleted policy still vouched for: %v %v", ok, err)
	}
	var active int
	if err := f2.db.QueryRow(`SELECT is_active FROM users WHERE id = ?`, f2.policy.PrincipalID).Scan(&active); err != nil || active != 0 {
		t.Fatalf("principal of a deleted policy is_active=%d (%v), want 0", active, err)
	}
}

// TestPolicyValidation keeps a policy from trusting more than one owner's pipelines.
func TestPolicyValidation(t *testing.T) {
	base := func() TrustPolicyInput {
		return TrustPolicyInput{Name: "p", IssuerPreset: PresetGitHub, Audience: "https://mcharbor.example", RoleIDs: []string{"r"}, ClaimRules: []ClaimRule{{Claim: "repository", Pattern: "acme/*"}}}
	}
	ok := base()
	if err := NormalizePolicyInput(&ok); err != nil || ok.Issuer != GitHubIssuer || ok.Audience != "https://mcharbor.example" || ok.TTLMinutes != 15 {
		t.Fatalf("defaults: %+v %v", ok, err)
	}
	cases := []struct {
		name   string
		mutate func(*TrustPolicyInput)
		want   error
	}{
		{"http issuer", func(in *TrustPolicyInput) { in.IssuerPreset, in.Issuer = PresetCustom, "http://ci.example" }, ErrWorkloadIssuerInvalid},
		{"issuer with query", func(in *TrustPolicyInput) { in.Issuer = "https://ci.example/?x=1" }, ErrWorkloadIssuerInvalid},
		{"unknown preset", func(in *TrustPolicyInput) { in.IssuerPreset = "jenkins" }, ErrWorkloadPresetInvalid},
		{"no rules", func(in *TrustPolicyInput) { in.ClaimRules = nil }, ErrWorkloadRulesInvalid},
		{"bad claim name", func(in *TrustPolicyInput) { in.ClaimRules = []ClaimRule{{Claim: "a b", Pattern: "x"}} }, ErrWorkloadRulesInvalid},
		{"any owner", func(in *TrustPolicyInput) { in.ClaimRules = []ClaimRule{{Claim: "repository", Pattern: "*/app"}} }, ErrWorkloadRulesUnbound},
		{"owner prefix only", func(in *TrustPolicyInput) { in.ClaimRules = []ClaimRule{{Claim: "repository", Pattern: "acme*"}} }, ErrWorkloadRulesUnbound},
		{"any sub", func(in *TrustPolicyInput) { in.ClaimRules = []ClaimRule{{Claim: "sub", Pattern: "repo:*"}} }, ErrWorkloadRulesUnbound},
		{"non-binding claim only", func(in *TrustPolicyInput) { in.ClaimRules = []ClaimRule{{Claim: "ref", Pattern: "refs/heads/main"}} }, ErrWorkloadRulesUnbound},
		{"ttl over 60", func(in *TrustPolicyInput) { in.TTLMinutes = 61 }, ErrWorkloadTTLInvalid},
		{"no role", func(in *TrustPolicyInput) { in.RoleIDs = nil }, ErrWorkloadRolesRequired},
		{"audience with space", func(in *TrustPolicyInput) { in.Audience = "a b" }, ErrWorkloadAudienceInvalid},
		{"empty audience", func(in *TrustPolicyInput) { in.Audience = "" }, ErrWorkloadAudienceInvalid},
	}
	for _, tc := range cases {
		in := base()
		tc.mutate(&in)
		if err := NormalizePolicyInput(&in); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	gl := TrustPolicyInput{Name: "g", IssuerPreset: PresetGitLab, Audience: "https://mcharbor.example", RoleIDs: []string{"r"}, ClaimRules: []ClaimRule{{Claim: "project_path", Pattern: "acme/infra"}}}
	if err := NormalizePolicyInput(&gl); err != nil || gl.Issuer != GitLabIssuer {
		t.Fatalf("gitlab preset: %+v %v", gl, err)
	}
}

// TestGlobMatch pins the rule pattern language: * spans slashes, ? is one character.
func TestGlobMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern, s string
		want       bool
	}{
		{"acme/*", "acme/app", true},
		{"acme/*", "acme/team/app", true},
		{"acme/*", "acme-evil/app", false},
		{"repo:acme/app:ref:refs/heads/*", "repo:acme/app:ref:refs/heads/main", true},
		{"repo:acme/app:ref:refs/heads/*", "repo:acme/app:pull_request", false},
		{"v?.*", "v1.2", true},
		{"main", "main2", false},
		{"*", "", true},
		{"a*b*c", "aXXbYYc", true},
		{"a*b*c", "aXXbYY", false},
	} {
		if got := globMatch(tc.pattern, tc.s); got != tc.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", tc.pattern, tc.s, got, tc.want)
		}
	}
}

// TestPurgeWorkloadJTIsDropsOnlyExpiredRecords keeps the replay table bounded without forgetting a
// token that is still valid.
func TestPurgeWorkloadJTIsDropsOnlyExpiredRecords(t *testing.T) {
	f := newWorkloadFixture(t)
	now := time.Now().UTC()
	for id, exp := range map[string]time.Time{"old": now.Add(-time.Minute), "live": now.Add(time.Hour)} {
		if _, err := f.db.Exec(`INSERT INTO api_key_workload_jtis (id, policy_id, expires_at) VALUES (?, ?, ?)`, id, f.policy.ID, exp.Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := f.svc.PurgeWorkloadJTIs(context.Background(), now)
	if err != nil || n != 1 {
		t.Fatalf("purged %d (%v), want 1", n, err)
	}
	var left string
	if err := f.db.QueryRow(`SELECT id FROM api_key_workload_jtis`).Scan(&left); err != nil || left != "live" {
		t.Fatalf("remaining record %q (%v), want live", left, err)
	}
}

// workloadRouteFixture mounts the policy routes behind the real gates and the public exchange.
func workloadRouteFixture(t *testing.T) (*workloadFixture, http.Handler) {
	t.Helper()
	f := newWorkloadFixture(t)
	for _, stmt := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('wl-admin', 'wl-admin', 'x'), ('viewer', 'viewer', 'x'), ('keys-admin', 'keys-admin', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-wl', 'r-wl', '["api_keys.workload.manage","stacks.manage","stacks.view"]'), ('r-view', 'r-view', '["api_keys.view"]'), ('r-keys', 'r-keys', '["api_keys.manage"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', 'wl-admin', 'r-wl', NULL), ('ur2', 'viewer', 'r-view', NULL), ('ur3', 'keys-admin', 'r-keys', NULL)`,
	} {
		if _, err := f.db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	app := &router.AppDeps{
		DB: f.db, RBACService: rbac.NewService(f.db), AuditLog: audit.NewLogger(f.db, "test-secret"),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	h := NewHandler(app)
	h.jwks = f.jwks
	mux := chi.NewRouter()
	mux.Route("/api", func(r chi.Router) {
		mountPublicRoutes(apispec.NewRouter(r, apispec.NewRegistry(), "/api", apispec.GroupPublic), app, h)
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					id := r.Header.Get("X-User")
					next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: id, Username: id})))
				})
			})
			mountRoutes(apispec.NewRouter(r, apispec.NewRegistry(), "/api", apispec.GroupProtected), app, h)
		})
	})
	return f, mux
}

func serve(mux http.Handler, method, path, caller, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if caller != "" {
		req.Header.Set("X-User", caller)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestWorkloadPolicyRoutesNeedTheWorkloadPermission: only api_keys.workload.manage changes a
// policy; api_keys.view reads them; api_keys.manage alone is not enough to create one.
func TestWorkloadPolicyRoutesNeedTheWorkloadPermission(t *testing.T) {
	f, mux := workloadRouteFixture(t)
	body := `{"name":"ci","issuerPreset":"github","claimRules":[{"claim":"repository","pattern":"acme/app"}],"roleIds":["r-deploy"]}`
	for _, caller := range []string{"viewer", "keys-admin"} {
		if rec := serve(mux, http.MethodPost, "/api/api-keys/workload-policies", caller, body); rec.Code != http.StatusForbidden {
			t.Errorf("create as %s: %d, want 403", caller, rec.Code)
		}
		if rec := serve(mux, http.MethodDelete, "/api/api-keys/workload-policies/"+f.policy.ID, caller, ""); rec.Code != http.StatusForbidden {
			t.Errorf("delete as %s: %d, want 403", caller, rec.Code)
		}
	}
	if rec := serve(mux, http.MethodGet, "/api/api-keys/workload-policies", "viewer", ""); rec.Code != http.StatusOK {
		t.Fatalf("list as viewer: %d, want 200", rec.Code)
	}
	if rec := serve(mux, http.MethodGet, "/api/api-keys/workload-policies", "keys-admin", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("list as keys-admin: %d, want 403", rec.Code)
	}
	rec := serve(mux, http.MethodPost, "/api/api-keys/workload-policies", "wl-admin", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create as wl-admin: %d %s, want 201", rec.Code, rec.Body.String())
	}
	rec = serve(mux, http.MethodPost, "/api/api-keys/workload-policies", "wl-admin",
		`{"name":"too-wide","issuerPreset":"github","claimRules":[{"claim":"repository","pattern":"acme/app"}],"roleIds":["r-other"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("granting a role the caller lacks: %d, want 400", rec.Code)
	}
	if rec := serve(mux, http.MethodDelete, "/api/api-keys/workload-policies/"+f.policy.ID, "wl-admin", ""); rec.Code != http.StatusOK {
		t.Fatalf("delete as wl-admin: %d %s", rec.Code, rec.Body.String())
	}
}

// TestWorkloadExchangeRouteAuditsWithoutTheToken guards the public route: no session needed, the
// key comes back once, and the audit row names the policy and claims but neither secret.
func TestWorkloadExchangeRouteAuditsWithoutTheToken(t *testing.T) {
	f, mux := workloadRouteFixture(t)
	token := f.issuer.token(t, nil)
	rec := serve(mux, http.MethodPost, "/api/auth/workload/exchange", "", `{"token":"`+token+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("exchange: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data WorkloadExchangeResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Data.PolicyID != f.policy.ID || !strings.HasPrefix(env.Data.Key, keyPrefix) {
		t.Fatalf("response %s (%v)", rec.Body.String(), err)
	}
	var action, details, username string
	if err := f.db.QueryRow(`SELECT action, details, COALESCE(username, '') FROM audit_logs WHERE action = 'apikey.workload_exchange'`).Scan(&action, &details, &username); err != nil {
		t.Fatalf("audit row: %v", err)
	}
	if strings.Contains(details, token) || strings.Contains(details, env.Data.Key) || !strings.Contains(details, "policy="+f.policy.ID) {
		t.Fatalf("audit details %q: want the policy, never the token or key", details)
	}
	if username != f.policy.PrincipalUsername {
		t.Fatalf("audit actor %q, want the workload principal %q", username, f.policy.PrincipalUsername)
	}

	replay := serve(mux, http.MethodPost, "/api/auth/workload/exchange", "", `{"token":"`+token+`"}`)
	if replay.Code != http.StatusUnauthorized || !strings.Contains(replay.Body.String(), string(ErrWorkloadReplayCode)) {
		t.Fatalf("replay: %d %s, want 401 %s", replay.Code, replay.Body.String(), ErrWorkloadReplayCode)
	}
	if rec := serve(mux, http.MethodPost, "/api/auth/workload/exchange", "", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body: %d, want 400", rec.Code)
	}
}
