// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testClientID = "11111111-2222-3333-4444-555555555555"
	testTenantID = "99999999-8888-7777-6666-555555555555"
	// testToken is JWT-shaped so the redaction tests can prove it never reaches an error.
	testToken = "eyJhbGciOiJSUzI1NiJ9.eyJhdWQiOiJzdG9yYWdlIn0.c2lnbmF0dXJl"
)

var guidSeq atomic.Int64

// uniqueGUID returns a client id no other test uses. azidentity keeps managed identity tokens
// in a process-wide cache keyed by identity, so tests that count token requests need their own.
func uniqueGUID() string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", guidSeq.Add(1)) }

// fakeIdentity stands in for IMDS, the App Service identity endpoint and the Entra token
// endpoint. It records every request and answers with a token that lives expiresIn seconds.
type fakeIdentity struct {
	mu        sync.Mutex
	reqs      []*http.Request
	forms     []url.Values
	expiresIn int
	status    int    // non-zero forces this status with errBody
	errBody   string // JSON error body
}

func (f *fakeIdentity) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	f.reqs = append(f.reqs, r.Clone(r.Context()))
	f.forms = append(f.forms, r.PostForm)
	status, body, ttl := f.status, f.errBody, f.expiresIn
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	base := "https://" + r.Host
	switch {
	case strings.HasSuffix(r.URL.Path, "/.well-known/openid-configuration"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token_endpoint": base + "/" + testTenantID + "/oauth2/v2.0/token", "issuer": base + "/" + testTenantID + "/v2.0",
			"authorization_endpoint": base + "/" + testTenantID + "/oauth2/v2.0/authorize",
		})
		return
	case strings.HasSuffix(r.URL.Path, "/discovery/instance"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tenant_discovery_endpoint": base + "/" + testTenantID + "/v2.0/.well-known/openid-configuration",
			"api-version":               "1.1",
			"metadata":                  []map[string]any{{"preferred_network": r.Host, "preferred_cache": r.Host, "aliases": []string{r.Host}}},
		})
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		if _, err := fmt.Fprint(w, body); err != nil {
			return
		}
		return
	}
	if ttl == 0 {
		ttl = 3600
	}
	if strings.Contains(r.URL.Path, "/oauth2/v2.0/token") {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": testToken, "token_type": "Bearer", "expires_in": ttl})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": testToken, "token_type": "Bearer", "resource": "https://storage.azure.com",
		"expires_in": strconv.Itoa(ttl), "expires_on": strconv.FormatInt(time.Now().Add(time.Duration(ttl)*time.Second).Unix(), 10),
	})
}

func (f *fakeIdentity) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

func (f *fakeIdentity) last() *http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1]
}

// redirectTransport sends every credential request to target, whatever host the SDK chose,
// so the real link-local IMDS address is never dialled.
type redirectTransport struct{ target *url.URL }

func (rt redirectTransport) Do(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = rt.target.Scheme, rt.target.Host
	r2.Host = rt.target.Host
	return http.DefaultClient.Do(r2)
}

// tlsRedirect sends every request, including MSAL's instance discovery call to the public
// login host, to the fake authority over its self-signed TLS.
type tlsRedirect struct {
	target *url.URL
	client *http.Client
}

func (rt tlsRedirect) Do(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host, r2.Host = rt.target.Scheme, rt.target.Host, rt.target.Host
	return rt.client.Do(r2)
}

// identityFixture wires a TLS blob fake (a bearer token only travels over TLS) and a plain-http
// identity fake into a client. env is what the platform would have injected.
func identityFixture(t *testing.T, auth string, env map[string]string, extra map[string]string) (*azureClient, *fakeBlob, *fakeIdentity, map[string]string) {
	t.Helper()
	blob := newFakeBlob("backups")
	bs := httptest.NewTLSServer(blob)
	t.Cleanup(bs.Close)
	id := &fakeIdentity{}
	is := httptest.NewServer(id)
	t.Cleanup(is.Close)
	tu, _ := url.Parse(is.URL)

	c := testClient()
	c.env.transport = bs.Client()
	c.env.credTransport = redirectTransport{target: tu}
	c.env.getenv = func(k string) string { return env[k] }
	cfg := baseCfg(map[string]string{cfgEndpoint: bs.URL, cfgAuthMethod: auth, cfgAccountKey: ""})
	for k, v := range extra {
		cfg[k] = v
	}
	return c, blob, id, cfg
}

func TestManagedIdentitySystemAssignedUsesIMDS(t *testing.T) {
	c, blob, id, cfg := identityFixture(t, authManagedIdentity, nil, nil)
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	r := id.last()
	if r.URL.Path != "/metadata/identity/oauth2/token" || r.Header.Get("Metadata") != "true" {
		t.Fatalf("want an IMDS token request, got %s %v", r.URL.Path, r.Header)
	}
	q := r.URL.Query()
	if got := q.Get("resource"); !strings.HasPrefix(got, "https://storage.azure.com") {
		t.Fatalf("resource = %q", got)
	}
	if q.Get("api-version") == "" {
		t.Fatal("IMDS request carries no api-version")
	}
	if q.Get("client_id") != "" || q.Get("object_id") != "" || q.Get("msi_res_id") != "" {
		t.Fatalf("system-assigned identity must send no selector: %v", q)
	}
	reqs := blob.calls("GET", "")
	if len(reqs) != 1 || reqs[0].auth != "Bearer "+testToken {
		t.Fatalf("want one Bearer request, got %+v", reqs)
	}
	if reqs[0].header.Get("x-ms-version") == "" {
		t.Fatal("blob request lacks x-ms-version")
	}
}

func TestManagedIdentityUserAssignedSendsClientID(t *testing.T) {
	cid := uniqueGUID()
	c, blob, id, cfg := identityFixture(t, authManagedIdentity, nil, map[string]string{cfgClientID: cid})
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	if got := id.last().URL.Query().Get("client_id"); got != cid {
		t.Fatalf("client_id = %q", got)
	}
	if reqs := blob.calls("GET", ""); len(reqs) != 1 || reqs[0].auth != "Bearer "+testToken {
		t.Fatalf("blob request: %+v", reqs)
	}
}

func TestManagedIdentityAppServiceEndpoint(t *testing.T) {
	env := map[string]string{"IDENTITY_ENDPOINT": "http://127.0.0.1:1/msi/token", "IDENTITY_HEADER": "hdr-secret-value"}
	t.Setenv("IDENTITY_ENDPOINT", env["IDENTITY_ENDPOINT"])
	t.Setenv("IDENTITY_HEADER", env["IDENTITY_HEADER"])
	cid := uniqueGUID()
	c, blob, id, cfg := identityFixture(t, authManagedIdentity, env, map[string]string{cfgClientID: cid})
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	r := id.last()
	if r.URL.Path != "/msi/token" || r.Header.Get("X-IDENTITY-HEADER") != "hdr-secret-value" {
		t.Fatalf("want an App Service request, got %s %v", r.URL.Path, r.Header)
	}
	if r.URL.Query().Get("client_id") != cid {
		t.Fatalf("client_id missing: %v", r.URL.Query())
	}
	if reqs := blob.calls("GET", ""); len(reqs) != 1 || reqs[0].auth != "Bearer "+testToken {
		t.Fatalf("blob request: %+v", reqs)
	}
}

func TestManagedIdentityTokenIsCachedAcrossOperations(t *testing.T) {
	c, blob, id, cfg := identityFixture(t, authManagedIdentity, nil, map[string]string{cfgClientID: uniqueGUID()})
	for i := 0; i < 3; i++ {
		if err := c.Test(ctxT(t), cfg); err != nil {
			t.Fatal(err)
		}
	}
	if n := id.count(); n != 1 {
		t.Fatalf("one token should serve three operations, identity endpoint saw %d requests", n)
	}
	if n := len(blob.calls("GET", "")); n != 3 {
		t.Fatalf("blob requests = %d", n)
	}
}

func TestManagedIdentityTokenIsRenewedBeforeExpiry(t *testing.T) {
	c, _, id, cfg := identityFixture(t, authManagedIdentity, nil, map[string]string{cfgClientID: uniqueGUID()})
	id.expiresIn = 90 // inside the SDK's refresh window, so every use fetches a new one
	for i := 0; i < 2; i++ {
		if err := c.Test(ctxT(t), cfg); err != nil {
			t.Fatal(err)
		}
	}
	if n := id.count(); n != 2 {
		t.Fatalf("a nearly expired token must be renewed, identity endpoint saw %d requests", n)
	}
}

func TestManagedIdentityCredentialsAreKeyedByIdentity(t *testing.T) {
	first, second := uniqueGUID(), uniqueGUID()
	c, _, id, cfg := identityFixture(t, authManagedIdentity, nil, map[string]string{cfgClientID: first})
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	cfg[cfgClientID] = second
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	if n := id.count(); n != 2 {
		t.Fatalf("a different identity needs its own token, saw %d requests", n)
	}
	if got := id.last().URL.Query().Get("client_id"); got != second {
		t.Fatalf("client_id = %q", got)
	}
}

func TestManagedIdentityFailureIsClassifiedWithoutLeaks(t *testing.T) {
	env := map[string]string{"IDENTITY_ENDPOINT": "http://127.0.0.1:1/msi/token", "IDENTITY_HEADER": "hdr-secret-value"}
	t.Setenv("IDENTITY_ENDPOINT", env["IDENTITY_ENDPOINT"])
	t.Setenv("IDENTITY_HEADER", env["IDENTITY_HEADER"])
	cid := uniqueGUID()
	c, _, id, cfg := identityFixture(t, authManagedIdentity, env, map[string]string{cfgClientID: cid})
	id.status = http.StatusBadRequest
	id.errBody = `{"error":"invalid_request","error_description":"Identity not found Bearer ` + testToken + ` hdr-secret-value"}`
	err := c.Test(ctxT(t), cfg)
	if !errors.Is(err, errAuth) {
		t.Fatalf("want errAuth, got %v", err)
	}
	for _, leak := range []string{testToken, "hdr-secret-value", "Bearer eyJ"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("error leaks %q: %v", leak, err)
		}
	}
	if !strings.Contains(err.Error(), cid) || !strings.Contains(err.Error(), "managed") && !strings.Contains(err.Error(), "identity") {
		t.Fatalf("error does not name the identity: %v", err)
	}
}

func TestManagedIdentityNoEndpointIsAnAuthError(t *testing.T) {
	c, _, _, cfg := identityFixture(t, authManagedIdentity, nil, map[string]string{cfgClientID: uniqueGUID()})
	c.env.credTransport = hangingTransport{}
	c.env.credTimeout = 300 * time.Millisecond
	err := c.Test(ctxT(t), cfg)
	if err == nil || !errors.Is(err, errAuth) {
		t.Fatalf("an unreachable identity endpoint is a sign-in failure, got %v", err)
	}
}

// hangingTransport behaves like an unroutable link-local address: the request never completes.
type hangingTransport struct{}

func (hangingTransport) Do(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestRolePermissionErrorForIdentityNamesTheRole(t *testing.T) {
	c, blob, _, cfg := identityFixture(t, authManagedIdentity, nil, map[string]string{cfgClientID: uniqueGUID()})
	blob.denyCode = "AuthorizationPermissionMismatch"
	err := c.Test(ctxT(t), cfg)
	if !errors.Is(err, errPermission) || !strings.Contains(err.Error(), "Storage Blob Data Contributor") {
		t.Fatalf("got %v", err)
	}
}

// workloadFixture adds the federated token file and a TLS authority, the way AKS injects them.
func workloadFixture(t *testing.T) (*azureClient, *fakeBlob, *fakeIdentity, map[string]string, string) {
	t.Helper()
	blob := newFakeBlob("backups")
	bs := httptest.NewTLSServer(blob)
	t.Cleanup(bs.Close)
	id := &fakeIdentity{}
	as := httptest.NewTLSServer(id)
	t.Cleanup(as.Close)

	file := filepath.Join(t.TempDir(), "token")
	const assertion = "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJzeXN0ZW06c2VydmljZWFjY291bnQifQ.ZmVkZXJhdGVk"
	if err := os.WriteFile(file, []byte(assertion), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"AZURE_TENANT_ID": testTenantID, "AZURE_CLIENT_ID": testClientID,
		"AZURE_FEDERATED_TOKEN_FILE": file, "AZURE_AUTHORITY_HOST": as.URL,
	}
	c := testClient()
	c.env.transport = bs.Client()
	au, _ := url.Parse(as.URL)
	c.env.credTransport = tlsRedirect{target: au, client: as.Client()}
	c.env.getenv = func(k string) string { return env[k] }
	cfg := baseCfg(map[string]string{cfgEndpoint: bs.URL, cfgAuthMethod: authWorkloadIdentity, cfgAccountKey: ""})
	return c, blob, id, cfg, assertion
}

func TestWorkloadIdentityExchangesFederatedToken(t *testing.T) {
	c, blob, id, cfg, assertion := workloadFixture(t)
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	var form url.Values
	for i, r := range id.reqs {
		if strings.Contains(r.URL.Path, "/oauth2/v2.0/token") {
			form = id.forms[i]
		}
	}
	if form == nil {
		t.Fatalf("no token request reached the authority: %d requests", id.count())
	}
	if form.Get("client_assertion") != assertion {
		t.Fatalf("client_assertion is not the file's content: %q", form.Get("client_assertion"))
	}
	if form.Get("client_assertion_type") != "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" ||
		form.Get("client_id") != testClientID || form.Get("grant_type") != "client_credentials" ||
		!strings.Contains(form.Get("scope"), "https://storage.azure.com/") {
		t.Fatalf("unexpected form: %v", form)
	}
	if reqs := blob.calls("GET", ""); len(reqs) != 1 || reqs[0].auth != "Bearer "+testToken {
		t.Fatalf("blob request: %+v", reqs)
	}
	before := id.count()
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	if id.count() != before {
		t.Fatalf("the second operation must reuse the cached token (%d -> %d requests)", before, id.count())
	}
}

func TestWorkloadIdentityConfigOverridesEnvironment(t *testing.T) {
	c, _, id, cfg, _ := workloadFixture(t)
	other := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	cfg[cfgClientID] = other
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	for i, r := range id.reqs {
		if strings.Contains(r.URL.Path, "/oauth2/v2.0/token") && id.forms[i].Get("client_id") != other {
			t.Fatalf("client_id = %q, want the configured one", id.forms[i].Get("client_id"))
		}
	}
}

func TestWorkloadIdentityRejectedAssertionIsClassifiedWithoutLeaks(t *testing.T) {
	c, _, id, cfg, assertion := workloadFixture(t)
	id.status = http.StatusBadRequest
	id.errBody = `{"error":"invalid_client","error_description":"AADSTS70021: No matching federated identity record found for presented assertion ` + assertion + `"}`
	err := c.Test(ctxT(t), cfg)
	if !errors.Is(err, errAuth) {
		t.Fatalf("want errAuth, got %v", err)
	}
	if strings.Contains(err.Error(), assertion) || strings.Contains(err.Error(), "eyJ") {
		t.Fatalf("error leaks the assertion: %v", err)
	}
	if !strings.Contains(err.Error(), "AADSTS70021") || !strings.Contains(err.Error(), "federated") {
		t.Fatalf("error lacks the actionable detail: %v", err)
	}
}

func TestWorkloadIdentityNeedsThePlatformEnvironment(t *testing.T) {
	for _, missing := range []string{"AZURE_TENANT_ID", "AZURE_CLIENT_ID", "AZURE_FEDERATED_TOKEN_FILE"} {
		c, _, _, cfg, _ := workloadFixture(t)
		real := c.env.getenv
		c.env.getenv = func(k string) string {
			if k == missing {
				return ""
			}
			return real(k)
		}
		err := c.Test(ctxT(t), cfg)
		var ce *configError
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), missing) {
			t.Errorf("missing %s: got %v", missing, err)
		}
	}
}

func TestIdentityModesRejectBadConfig(t *testing.T) {
	cases := []struct {
		name  string
		extra map[string]string
		field string
	}{
		{"managed bad client id", map[string]string{cfgAuthMethod: authManagedIdentity, cfgClientID: "not-a-guid"}, cfgClientID},
		{"workload bad tenant", map[string]string{cfgAuthMethod: authWorkloadIdentity, cfgTenantID: "x"}, cfgTenantID},
		{"managed over http", map[string]string{cfgAuthMethod: authManagedIdentity, cfgEndpoint: "http://127.0.0.1:10000/devstoreaccount1"}, cfgEndpoint},
		{"workload over http", map[string]string{cfgAuthMethod: authWorkloadIdentity, cfgEndpoint: "http://127.0.0.1:10000/devstoreaccount1"}, cfgEndpoint},
	}
	for _, tc := range cases {
		cfg := baseCfg(tc.extra)
		cfg[cfgAccountKey] = ""
		_, err := parseConfig(cfg, fixedNow)
		var ce *configError
		if !errors.As(err, &ce) || ce.field != tc.field {
			t.Errorf("%s: got %v", tc.name, err)
		}
	}
	for _, auth := range []string{authManagedIdentity, authWorkloadIdentity} {
		cfg := baseCfg(map[string]string{cfgAuthMethod: auth, cfgAccountKey: ""})
		ac, err := parseConfig(cfg, fixedNow)
		if err != nil || ac.auth != auth {
			t.Errorf("%s with no secrets must validate: %v", auth, err)
		}
	}
}

func TestManagedIdentityIgnoresStoredSecrets(t *testing.T) {
	cfg := baseCfg(map[string]string{cfgAuthMethod: authManagedIdentity, cfgTenantID: "stale", cfgClientSecret: "stale-secret"})
	ac, err := parseConfig(cfg, fixedNow)
	if err != nil || ac.tenantID != "" || ac.clientSecret != "" {
		t.Fatalf("a leftover tenant or secret must not be kept: %+v %v", ac, err)
	}
}

func TestRedactStripsBearerTokensAndJWTs(t *testing.T) {
	ac := azureConfig{extraSecrets: []string{"hdr-secret-value"}}
	got := ac.redact("Authorization: Bearer " + testToken + " body " + testToken + " header hdr-secret-value")
	for _, leak := range []string{testToken, "eyJ", "hdr-secret-value"} {
		if strings.Contains(got, leak) {
			t.Fatalf("redact kept %q: %s", leak, got)
		}
	}
}

func TestIdentitySchemaDescribesBothModes(t *testing.T) {
	for _, f := range azureConfigSchema() {
		if f.Key == cfgAuthMethod && (!strings.Contains(f.Help, authManagedIdentity) || !strings.Contains(f.Help, authWorkloadIdentity)) {
			t.Fatalf("auth_method help omits the new modes: %q", f.Help)
		}
	}
}
