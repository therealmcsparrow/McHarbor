// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apikeyusage"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestCanonicalStringIsTheDocumentedVector pins the canonical form and the HMAC to the worked
// example in .documentation/how-to/signed-requests, so the docs and the server cannot drift.
func TestCanonicalStringIsTheDocumentedVector(t *testing.T) {
	canonical, err := CanonicalString(SignedParts{
		KeyPrefix: "mch_0123abcd", Method: "post", Path: "/api/stacks/web/deploy", RawQuery: "env=prod&b=2&a=hello%20world&a=1",
		Timestamp: "1766361600", Nonce: "0123456789abcdef", BodyHash: emptyBodyHash(),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "MCHARBOR-HMAC-SHA256\nmch_0123abcd\nPOST\n/api/stacks/web/deploy\na=hello%20world&a=1&b=2&env=prod\n1766361600\n0123456789abcdef\n" +
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if canonical != want {
		t.Fatalf("canonical =\n%q\nwant\n%q", canonical, want)
	}
	const secret = "mchs_0000000000000000000000000000000000000000000000000000000000000000"
	if got := Sign(secret, canonical); got != documentedSignature {
		t.Fatalf("Sign = %s, want %s", got, documentedSignature)
	}
}

// documentedSignature is the signature of the worked example in the how-to page.
const documentedSignature = "v1=f714f76083f7b698bb99491863b461b8b42482709c03a23370b69a42df6a3720"

// TestCanonicalQueryEncodesAndSorts guards the two rules a client must reproduce: RFC 3986
// encoding (space is %20, never +) and a byte-wise sort of the encoded pairs.
func TestCanonicalQueryEncodesAndSorts(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"b=2&a=1":             "a=1&b=2",
		"q=a+b":               "q=a%20b",
		"q=a%2Bb&q=%7E":       "q=a%2Bb&q=~",
		"a-=x&a=y":            "a=y&a-=x",
		"path=/x/y&flag":      "flag=&path=%2Fx%2Fy",
		"k=%E2%9C%93&k=plain": "k=%E2%9C%93&k=plain",
	}
	for raw, want := range cases {
		got, err := CanonicalQuery(raw)
		if err != nil {
			t.Fatalf("CanonicalQuery(%q): %v", raw, err)
		}
		if got != want {
			t.Errorf("CanonicalQuery(%q) = %q, want %q", raw, got, want)
		}
	}
}

// signedFixture is a database with one signed key, one plain key, the middleware chain with
// both admissions, an audit logger and a clock the test controls.
type signedFixture struct {
	db      *sql.DB
	svc     *Service
	enc     *encryption.Service
	signed  *CreateAPIKeyResult
	plain   *CreateAPIKeyResult
	sink    *captureSink
	handler http.Handler
	now     time.Time
	// seenBody is what the protected handler read, to prove the body survived hashing.
	seenBody []byte
}

func newSignedFixture(t *testing.T) *signedFixture {
	t.Helper()
	database, svc := exchangeFixture(t)
	enc, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	svc.WithEncryption(enc)
	f := &signedFixture{db: database, svc: svc, enc: enc, sink: &captureSink{}, now: time.Unix(1766361600, 0).UTC()}
	f.signed = mustCreate(t, svc, &CreateAPIKeyInput{Name: "signed", Scopes: []string{"stacks.view"}, RequireSignedRequests: true})
	f.plain = mustCreate(t, svc, &CreateAPIKeyInput{Name: "plain", Scopes: []string{"stacks.view"}})

	signer := newRequestSigner(database, enc, audit.NewLogger(database, "s"))
	signer.now = func() time.Time { return f.now }
	reg := rbac.NewAPIKeyAdmissionRegistry()
	if err := reg.Register(signingAdmissionName, signer.Admission()); err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		f.seenBody = body
		w.WriteHeader(http.StatusNoContent)
	})
	f.handler = rbac.APIKeyMiddleware(database, auth.NewService(database), &rbac.UsageRecording{Sink: f.sink}, reg)(next)
	return f
}

// signedRequest builds a request signed with secret at ts; mutate runs after signing, so a
// test can tamper with what was signed.
func signedRequest(t *testing.T, method, target, key, secret string, body []byte, ts time.Time, nonce string, mutate func(*http.Request)) *http.Request {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	req.Header.Set("Authorization", "Bearer "+key)
	if secret != "" {
		sum := sha256.Sum256(body)
		resign(t, req, key, secret, ts, nonce, hex.EncodeToString(sum[:]))
	}
	if mutate != nil {
		mutate(req)
	}
	return req
}

// serve runs req and returns the status and the envelope's code.
func (f *signedFixture) serve(req *http.Request) (int, string) {
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	var env struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		return rec.Code, ""
	}
	return rec.Code, env.Code
}

// TestSignedRequestsMiddleware is the verification matrix: what a key with the flag accepts,
// what it refuses and why, and that a key without the flag is untouched.
func TestSignedRequestsMiddleware(t *testing.T) {
	f := newSignedFixture(t)
	secret := f.signed.SigningSecret
	if !strings.HasPrefix(secret, signingSecretPrefix) {
		t.Fatalf("create did not return a signing secret: %q", secret)
	}
	body := []byte(`{"pull":true}`)

	cases := []struct {
		name     string
		req      func() *http.Request
		wantCode int
		wantErr  string
	}{
		{"valid GET with query", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks?env=prod&b=2&a=x%20y", f.signed.Key, secret, nil, f.now, "nonce-get-000000001", nil)
		}, http.StatusNoContent, ""},
		{"valid POST with body", func() *http.Request {
			return signedRequest(t, http.MethodPost, "/api/stacks/web/deploy", f.signed.Key, secret, body, f.now.Add(-4*time.Minute), "nonce-post-00000001", nil)
		}, http.StatusNoContent, ""},
		{"Bearer only, flag on", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, "", nil, f.now, "", nil)
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureRequired)},
		{"wrong secret", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, secret+"x", nil, f.now, "nonce-bad-000000001", nil)
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureInvalid)},
		{"tampered body", func() *http.Request {
			return signedRequest(t, http.MethodPost, "/api/stacks/web/deploy", f.signed.Key, secret, body, f.now, "nonce-tamper-000001", func(r *http.Request) {
				r.Body = io.NopCloser(strings.NewReader(`{"pull":false}`))
			})
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureInvalid)},
		{"tampered query", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks?env=prod", f.signed.Key, secret, nil, f.now, "nonce-query-0000001", func(r *http.Request) {
				r.URL.RawQuery = "env=staging"
			})
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureInvalid)},
		{"stale timestamp", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, secret, nil, f.now.Add(-301*time.Second), "nonce-stale-0000001", nil)
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureStale)},
		{"future timestamp", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, secret, nil, f.now.Add(301*time.Second), "nonce-future-000001", nil)
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureStale)},
		{"short nonce", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, secret, nil, f.now, "short", nil)
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureMalformed)},
		{"UNSIGNED-PAYLOAD on a small body", func() *http.Request {
			return signedRequest(t, http.MethodPost, "/api/stacks/web/deploy", f.signed.Key, secret, body, f.now, "nonce-unsigned-0001", func(r *http.Request) {
				r.Header.Set("Content-Type", "application/octet-stream")
				resign(t, r, f.signed.Key, secret, f.now, "nonce-unsigned-0001", UnsignedPayload)
			})
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureMalformed)},
		{"UNSIGNED-PAYLOAD on an unsized JSON body", func() *http.Request {
			return signedRequest(t, http.MethodPost, "/api/stacks/web/deploy", f.signed.Key, secret, body, f.now, "nonce-unsigned-0002", func(r *http.Request) {
				r.ContentLength = -1
				r.Header.Set("Content-Type", "application/json")
				resign(t, r, f.signed.Key, secret, f.now, "nonce-unsigned-0002", UnsignedPayload)
			})
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureMalformed)},
		{"UNSIGNED-PAYLOAD on an unsized octet-stream upload", func() *http.Request {
			return signedRequest(t, http.MethodPut, "/api/volumes/v/files", f.signed.Key, secret, body, f.now, "nonce-unsigned-0003", func(r *http.Request) {
				r.ContentLength = -1
				r.Header.Set("Content-Type", "application/octet-stream")
				resign(t, r, f.signed.Key, secret, f.now, "nonce-unsigned-0003", UnsignedPayload)
			})
		}, http.StatusNoContent, ""},
		{"no content hash header", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, secret, nil, f.now, "nonce-nohash-000001", func(r *http.Request) {
				r.Header.Del(HeaderContentSHA256)
			})
		}, http.StatusUnauthorized, string(ErrAPIKeySignatureMalformed)},
		{"flag off, Bearer only", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.plain.Key, "", nil, f.now, "", nil)
		}, http.StatusNoContent, ""},
		{"flag off, junk signature headers ignored", func() *http.Request {
			return signedRequest(t, http.MethodGet, "/api/stacks", f.plain.Key, "not-a-secret", nil, f.now.Add(-time.Hour), "x", nil)
		}, http.StatusNoContent, ""},
	}
	for _, c := range cases {
		status, code := f.serve(c.req())
		if status != c.wantCode || code != c.wantErr {
			t.Errorf("%s: got %d %q, want %d %q", c.name, status, code, c.wantCode, c.wantErr)
		}
	}
	// The Bearer middleware records refusals only; every one of the ten above is attributed
	// to the signed key with the signature outcome.
	refused := 0
	for _, e := range f.sink.events {
		if e.APIKeyID != f.signed.ID || e.Outcome != apikeyusage.OutcomeSignatureInvalid {
			t.Errorf("usage event %s %q, want the signed key with %q", e.APIKeyID, e.Outcome, apikeyusage.OutcomeSignatureInvalid)
		}
		refused++
	}
	if refused != 10 {
		t.Errorf("%d refusals recorded, want 10", refused)
	}
}

// TestSignedBodyReachesTheHandlerIntact guards the buffering: the handler reads the very
// bytes that were hashed.
func TestSignedBodyReachesTheHandlerIntact(t *testing.T) {
	f := newSignedFixture(t)
	body := []byte(`{"pull":true,"note":"ünïcode"}`)
	status, code := f.serve(signedRequest(t, http.MethodPost, "/api/stacks/web/deploy", f.signed.Key, f.signed.SigningSecret, body, f.now, "nonce-body-00000001", nil))
	if status != http.StatusNoContent {
		t.Fatalf("status %d %q", status, code)
	}
	if !bytes.Equal(f.seenBody, body) {
		t.Fatalf("handler read %q, want %q", f.seenBody, body)
	}
}

// TestSignedKeyDuringASealedVault: the signing secret cannot be opened while the vault is sealed, so a
// signed key is answered "sealed, try again" rather than a broken server, and a plain key still works.
func TestSignedKeyDuringASealedVault(t *testing.T) {
	f := newSignedFixture(t)
	f.enc.Seal()
	code, msg := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, f.signed.SigningSecret, nil, f.now, "nonce-sealed-000001", nil))
	if code != http.StatusServiceUnavailable || msg != "err.seal.vault_sealed" {
		t.Fatalf("signed key while sealed = %d %q, want 503 err.seal.vault_sealed", code, msg)
	}
	if code, msg := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", f.plain.Key, "", nil, f.now, "", nil)); code != http.StatusNoContent {
		t.Fatalf("plain key while sealed = %d %q, want 204", code, msg)
	}
}

// TestSignedNonceIsSpentOnce guards replay protection: the same signed request twice is
// refused the second time, and a refused request does not spend its nonce.
func TestSignedNonceIsSpentOnce(t *testing.T) {
	f := newSignedFixture(t)
	secret := f.signed.SigningSecret
	mk := func(s string) *http.Request {
		return signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, s, nil, f.now, "nonce-replay-000001", nil)
	}
	if status, code := f.serve(mk(secret + "wrong")); code != string(ErrAPIKeySignatureInvalid) {
		t.Fatalf("bad signature: %d %q", status, code)
	}
	if status, code := f.serve(mk(secret)); status != http.StatusNoContent {
		t.Fatalf("first valid use refused: %d %q (a failed attempt must not spend the nonce)", status, code)
	}
	if status, code := f.serve(mk(secret)); status != http.StatusUnauthorized || code != string(ErrAPIKeySignatureReplayed) {
		t.Fatalf("replay: got %d %q, want 401 %s", status, code, ErrAPIKeySignatureReplayed)
	}
	purged, err := f.svc.PurgeSignatureNonces(context.Background(), f.now.Add(SignatureWindow+time.Second))
	if err != nil || purged != 1 {
		t.Fatalf("PurgeSignatureNonces = %d, %v; want 1 row", purged, err)
	}
}

// TestSignedRefusalIsAuditedWithoutSecrets guards the audit row: it names the reason, and
// never the signature, the nonce or the secret; repeats within a minute are throttled.
func TestSignedRefusalIsAuditedWithoutSecrets(t *testing.T) {
	f := newSignedFixture(t)
	for i := 0; i < 3; i++ {
		f.serve(signedRequest(t, http.MethodGet, "/api/stacks", f.signed.Key, f.signed.SigningSecret+"x", nil, f.now, "nonce-audit-000000"+strconv.Itoa(i), nil))
	}
	rows, err := f.db.Query(`SELECT action, entity_id, COALESCE(details, '') FROM audit_logs WHERE entity_type = 'api_key' LIMIT 100`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("closing rows: %v", err)
		}
	}()
	n := 0
	for rows.Next() {
		var action, entity, details string
		if err := rows.Scan(&action, &entity, &details); err != nil {
			t.Fatal(err)
		}
		if action != "signature_refused" {
			continue
		}
		n++
		if entity != f.signed.ID || details != "reason=signature_invalid" {
			t.Errorf("audit row = %s %q", entity, details)
		}
		if strings.Contains(details, "mchs_") || strings.Contains(details, "v1=") || strings.Contains(details, "nonce-") {
			t.Errorf("audit row leaks request material: %q", details)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d signature_refused rows for three refusals inside a minute, want 1", n)
	}
}

// resign signs req for key with bodyHash, as a client sends it: the hash header included.
func resign(t *testing.T, req *http.Request, key, secret string, ts time.Time, nonce, bodyHash string) {
	t.Helper()
	stamp := strconv.FormatInt(ts.Unix(), 10)
	canonical, err := CanonicalString(SignedParts{
		KeyPrefix: key[:keyPrefixLen], Method: req.Method, Path: req.URL.EscapedPath(), RawQuery: req.URL.RawQuery,
		Timestamp: stamp, Nonce: nonce, BodyHash: bodyHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(HeaderContentSHA256, bodyHash)
	req.Header.Set(HeaderTimestamp, stamp)
	req.Header.Set(HeaderNonce, nonce)
	req.Header.Set(HeaderSignature, Sign(secret, canonical))
}

// TestExchangedChildOfSignedKeyMustSign guards the exchange path: a short-lived child of a
// signed key cannot shed the requirement, and signs with a secret of its own, never the parent's.
func TestExchangedChildOfSignedKeyMustSign(t *testing.T) {
	f := newSignedFixture(t)
	child, err := f.svc.Exchange(context.Background(), f.signed.ID, &ExchangeAPIKeyInput{}, time.Now().UTC())
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if status, code := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", child.Key, "", nil, f.now, "", nil)); code != string(ErrAPIKeySignatureRequired) {
		t.Fatalf("child, Bearer only: %d %q", status, code)
	}
	if !strings.HasPrefix(child.SigningSecret, signingSecretPrefix) || child.SigningSecret == f.signed.SigningSecret {
		t.Fatalf("exchange did not return a secret of the child's own: %q", child.SigningSecret)
	}
	if status, code := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", child.Key, f.signed.SigningSecret, nil, f.now, "nonce-child-0000001", nil)); code != string(ErrAPIKeySignatureInvalid) {
		t.Fatalf("child signed with the parent's secret: %d %q, want %s", status, code, ErrAPIKeySignatureInvalid)
	}
	if status, code := f.serve(signedRequest(t, http.MethodGet, "/api/stacks", child.Key, child.SigningSecret, nil, f.now, "nonce-child-0000002", nil)); status != http.StatusNoContent {
		t.Fatalf("child signed with its own secret: %d %q", status, code)
	}
}

// TestSigningSecretLifecycle guards the secret's storage and the flag's edits: sealed at
// rest, shown only when minted, replaced on rotation, cleared when switched off.
func TestSigningSecretLifecycle(t *testing.T) {
	f := newSignedFixture(t)
	ctx := context.Background()
	var stored string
	if err := f.db.QueryRow(`SELECT signing_secret FROM api_keys WHERE id = ?`, f.signed.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "" || strings.Contains(stored, f.signed.SigningSecret) {
		t.Fatalf("signing secret is not sealed at rest: %q", stored)
	}
	if !mustGet(t, f.svc, f.signed.ID).RequireSignedRequests {
		t.Fatal("list/get does not report requireSignedRequests")
	}

	on, off := true, false
	again, err := f.svc.Update(ctx, f.signed.ID, &UpdateAPIKeyInput{RequireSignedRequests: &on})
	if err != nil || again.SigningSecret != "" {
		t.Fatalf("re-sending the flag minted a secret: %q, %v", again.SigningSecret, err)
	}
	cleared, err := f.svc.Update(ctx, f.signed.ID, &UpdateAPIKeyInput{RequireSignedRequests: &off})
	if err != nil || cleared.RequireSignedRequests || cleared.SigningSecret != "" {
		t.Fatalf("switch off: %+v, %v", cleared, err)
	}
	if err := f.db.QueryRow(`SELECT signing_secret FROM api_keys WHERE id = ?`, f.signed.ID).Scan(&stored); err != nil || stored != "" {
		t.Fatalf("switch off left the sealed secret: %q, %v", stored, err)
	}
	enabled, err := f.svc.Update(ctx, f.plain.ID, &UpdateAPIKeyInput{RequireSignedRequests: &on})
	if err != nil || !enabled.RequireSignedRequests || !strings.HasPrefix(enabled.SigningSecret, signingSecretPrefix) {
		t.Fatalf("switch on: %+v, %v", enabled, err)
	}
	rotated, err := f.svc.Rotate(ctx, mustGet(t, f.svc, f.plain.ID))
	if err != nil || !rotated.RequireSignedRequests || rotated.SigningSecret == "" || rotated.SigningSecret == enabled.SigningSecret {
		t.Fatalf("rotation must keep the flag with a new secret: %+v, %v", rotated, err)
	}

	noEnc := NewService(f.db, f.svc.rbac)
	if _, err := noEnc.Create(ctx, "user-1", &CreateAPIKeyInput{Name: "x", Scopes: []string{"stacks.view"}, RequireSignedRequests: true}); err == nil {
		t.Fatal("a signed key was created without an encryption service")
	}
}
