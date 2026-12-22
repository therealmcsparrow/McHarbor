// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workloadjwt

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// issuerFixture is a TLS issuer that serves discovery and a JWKS it can swap.
type issuerFixture struct {
	srv     *httptest.Server
	rsaKey  *rsa.PrivateKey
	ecKey   *ecdsa.PrivateKey
	jwks    atomic.Value
	fetches atomic.Int32
	fail    atomic.Bool
}

func newIssuer(t *testing.T) *issuerFixture {
	t.Helper()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &issuerFixture{rsaKey: rsaKey, ecKey: ecKey}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			writeJSON(t, w, map[string]string{"issuer": f.srv.URL, "jwks_uri": f.srv.URL + "/keys"})
		case "/keys":
			f.fetches.Add(1)
			if f.fail.Load() {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			writeJSON(t, w, f.jwks.Load())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	f.publish("rsa-1", "ec-1")
	return f
}

// publish serves the RSA key under rsaKid and the EC key under ecKid.
func (f *issuerFixture) publish(rsaKid, ecKid string) {
	f.jwks.Store(map[string]any{"keys": []map[string]string{
		{"kty": "RSA", "kid": rsaKid, "use": "sig", "n": b64(f.rsaKey.N.Bytes()), "e": b64(big.NewInt(int64(f.rsaKey.E)).Bytes())},
		{"kty": "EC", "kid": ecKid, "crv": "P-256", "x": b64(pad(f.ecKey.X.Bytes(), 32)), "y": b64(pad(f.ecKey.Y.Bytes(), 32))},
	}})
}

func (f *issuerFixture) cache() *JWKSCache { return NewJWKSCache(f.srv.Client()) }

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encoding fixture response: %v", err)
	}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func pad(b []byte, n int) []byte {
	out := make([]byte, n)
	copy(out[n-len(b):], b)
	return out
}

// sign builds a compact JWS with the named algorithm. "HS256" signs with the RSA modulus as the
// shared secret, the classic algorithm-confusion attack; "none" leaves a junk signature.
func (f *issuerFixture) sign(t *testing.T, alg, kid string, claims map[string]any, extraHeader map[string]any) string {
	t.Helper()
	head := map[string]any{"alg": alg, "typ": "JWT", "kid": kid}
	for k, v := range extraHeader {
		head[k] = v
	}
	hj, err := json.Marshal(head)
	if err != nil {
		t.Fatal(err)
	}
	cj, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	input := b64(hj) + "." + b64(cj)
	digest := sha256.Sum256([]byte(input))
	var sig []byte
	switch alg {
	case "RS256":
		sig, err = rsa.SignPKCS1v15(rand.Reader, f.rsaKey, crypto.SHA256, digest[:])
	case "PS256":
		sig, err = rsa.SignPSS(rand.Reader, f.rsaKey, crypto.SHA256, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	case "ES256":
		var r, s *big.Int
		r, s, err = ecdsa.Sign(rand.Reader, f.ecKey, digest[:])
		if err == nil {
			sig = append(pad(r.Bytes(), 32), pad(s.Bytes(), 32)...)
		}
	case "HS256":
		mac := hmac.New(sha256.New, f.rsaKey.N.Bytes())
		mac.Write([]byte(input))
		sig = mac.Sum(nil)
	default:
		sig = []byte("x")
	}
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + b64(sig)
}

func (f *issuerFixture) claims(now time.Time) map[string]any {
	return map[string]any{
		"iss": f.srv.URL, "aud": "mcharbor", "sub": "repo:acme/app:ref:refs/heads/main",
		"repository": "acme/app", "jti": "jti-1",
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
}

func with(base map[string]any, k string, v any) map[string]any {
	out := map[string]any{}
	for kk, vv := range base {
		out[kk] = vv
	}
	if v == nil {
		delete(out, k)
	} else {
		out[k] = v
	}
	return out
}

func verify(t *testing.T, f *issuerFixture, cache *JWKSCache, raw string, now time.Time) error {
	t.Helper()
	tok, err := Parse(raw)
	if err != nil {
		return err
	}
	return Verify(context.Background(), tok, cache, f.srv.URL, now)
}

// TestVerifyTable is the verification contract: the accepted algorithms verify, every other
// algorithm and every bad claim is refused with its own sentinel.
func TestVerifyTable(t *testing.T) {
	f := newIssuer(t)
	now := time.Now().UTC().Truncate(time.Second)
	good := f.claims(now)

	cases := []struct {
		name  string
		token func() string
		want  error
	}{
		{"RS256 verifies", func() string { return f.sign(t, "RS256", "rsa-1", good, nil) }, nil},
		{"PS256 verifies", func() string { return f.sign(t, "PS256", "rsa-1", good, nil) }, nil},
		{"ES256 verifies", func() string { return f.sign(t, "ES256", "ec-1", good, nil) }, nil},
		{"no kid tries every key", func() string { return f.sign(t, "ES256", "", good, nil) }, nil},
		{"alg none refused", func() string { return f.sign(t, "none", "rsa-1", good, nil) }, ErrAlgorithm},
		{"HS256 with the public key refused", func() string { return f.sign(t, "HS256", "rsa-1", good, nil) }, ErrAlgorithm},
		{"RS256 header on the EC key refused", func() string {
			tok := f.sign(t, "ES256", "ec-1", good, nil)
			parts := strings.Split(tok, ".")
			hj, err := json.Marshal(map[string]any{"alg": "RS256", "kid": "ec-1"})
			if err != nil {
				t.Fatal(err)
			}
			return b64(hj) + "." + parts[1] + "." + parts[2]
		}, ErrSignature},
		{"tampered payload refused", func() string {
			tok := f.sign(t, "RS256", "rsa-1", good, nil)
			parts := strings.Split(tok, ".")
			cj, err := json.Marshal(with(good, "repository", "evil/app"))
			if err != nil {
				t.Fatal(err)
			}
			return parts[0] + "." + b64(cj) + "." + parts[2]
		}, ErrSignature},
		{"wrong issuer refused", func() string { return f.sign(t, "RS256", "rsa-1", with(good, "iss", "https://evil.example"), nil) }, ErrIssuer},
		{"expired refused", func() string {
			return f.sign(t, "RS256", "rsa-1", with(good, "exp", now.Add(-2*time.Minute).Unix()), nil)
		}, ErrExpired},
		{"expired within skew accepted", func() string {
			return f.sign(t, "RS256", "rsa-1", with(good, "exp", now.Add(-30*time.Second).Unix()), nil)
		}, nil},
		{"nbf in the future refused", func() string {
			return f.sign(t, "RS256", "rsa-1", with(good, "nbf", now.Add(5*time.Minute).Unix()), nil)
		}, ErrNotYetValid},
		{"nbf within skew accepted", func() string {
			return f.sign(t, "RS256", "rsa-1", with(good, "nbf", now.Add(30*time.Second).Unix()), nil)
		}, nil},
		{"iat in the future refused", func() string {
			return f.sign(t, "RS256", "rsa-1", with(good, "iat", now.Add(5*time.Minute).Unix()), nil)
		}, ErrNotYetValid},
		{"iat past the 6 h cap refused", func() string {
			return f.sign(t, "RS256", "rsa-1", with(with(good, "iat", now.Add(-7*time.Hour).Unix()), "nbf", nil), nil)
		}, ErrTooOld},
		{"lifetime too long refused", func() string {
			return f.sign(t, "RS256", "rsa-1", with(good, "exp", now.Add(48*time.Hour).Unix()), nil)
		}, ErrLifetime},
		{"missing exp refused", func() string { return f.sign(t, "RS256", "rsa-1", with(good, "exp", nil), nil) }, ErrClaimMissing},
		{"missing iat refused", func() string { return f.sign(t, "RS256", "rsa-1", with(good, "iat", nil), nil) }, ErrClaimMissing},
		{"missing jti refused", func() string { return f.sign(t, "RS256", "rsa-1", with(good, "jti", nil), nil) }, ErrClaimMissing},
		{"crit header refused", func() string {
			return f.sign(t, "RS256", "rsa-1", good, map[string]any{"crit": []string{"exp"}})
		}, ErrMalformed},
		{"unknown kid refused", func() string { return f.sign(t, "RS256", "rsa-9", good, nil) }, ErrUnknownKey},
	}
	cache := f.cache()
	for _, tc := range cases {
		err := verify(t, f, cache, tc.token(), now)
		if tc.want == nil && err != nil {
			t.Errorf("%s: %v, want success", tc.name, err)
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// TestParseRefusesMalformedInput keeps the shape check strict before any key is looked at.
func TestParseRefusesMalformedInput(t *testing.T) {
	for _, raw := range []string{"", "a.b", "a.b.c.d", "a..c", "!!!.e30.c2ln", strings.Repeat("a", MaxTokenBytes+1)} {
		if _, err := Parse(raw); !errors.Is(err, ErrMalformed) {
			t.Errorf("Parse(%.20q): %v, want ErrMalformed", raw, err)
		}
	}
}

// TestAudienceAndValue cover the claim readers the trust-policy rules depend on.
func TestAudienceAndValue(t *testing.T) {
	tok, err := Parse(b64([]byte(`{"alg":"RS256"}`)) + "." +
		b64([]byte(`{"aud":["other","mcharbor"],"run_id":12345678901234567890,"ok":true,"obj":{"a":1}}`)) + ".c2ln")
	if err != nil {
		t.Fatal(err)
	}
	c := tok.Claims()
	if !c.HasAudience("mcharbor") || c.HasAudience("mchar") || c.HasAudience("") {
		t.Fatal("array audience must match exactly one member, nothing partial")
	}
	if v, ok := c.Value("run_id"); !ok || v != "12345678901234567890" {
		t.Fatalf("large number rendered %q, want the exact digits", v)
	}
	if v, ok := c.Value("ok"); !ok || v != "true" {
		t.Fatalf("bool rendered %q", v)
	}
	if _, ok := c.Value("obj"); ok {
		t.Fatal("an object claim must not match a rule")
	}
	if _, ok := c.Value("absent"); ok {
		t.Fatal("an absent claim must not match a rule")
	}
}
