// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workloadjwt

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Fetch bounds. Each document is capped in size, each request in time, and an issuer is contacted at
// most once per RefreshFloor, failures included, so an unauthenticated caller sending random kids
// cannot turn the exchange into a request amplifier. Keys stay usable for StaleGrace past CacheTTL
// while the issuer cannot be reached, so an issuer outage of under an hour does not stop CI.
const (
	CacheTTL        = 10 * time.Minute
	StaleGrace      = 50 * time.Minute
	RefreshFloor    = 30 * time.Second
	FetchTimeout    = 10 * time.Second
	MaxDocumentSize = 256 << 10
	maxKeys         = 64
	maxRedirects    = 3
)

// ErrInsecureURL is returned for an issuer or JWKS address that is not plain https.
var ErrInsecureURL = errors.New("issuer and key set addresses must be https")

// PublicKey is one usable key of an issuer's JWKS.
type PublicKey struct {
	Kid string
	Alg string
	Key crypto.PublicKey
}

// jwk is the wire form of one key; fields this package does not use are ignored.
type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// JWKSCache fetches and caches each issuer's signing keys through OIDC discovery, over https only.
type JWKSCache struct {
	client *http.Client
	now    func() time.Time

	mu      sync.Mutex
	issuers map[string]*issuerState
}

// issuerState is one issuer's keys and fetch history. Its lock is held across a fetch, so
// concurrent requests for one issuer cost one fetch while other issuers are not held up.
type issuerState struct {
	mu        sync.Mutex
	keys      []PublicKey
	fetchedAt time.Time // last successful fetch; zero before the first
	attemptAt time.Time // last fetch attempt, failed ones included
	lastErr   error
}

// NewJWKSCache wraps client, which should be an SSRF-guarded client (core/egress) in production.
// Its redirect policy is replaced: every hop must stay on https, and at most three are followed.
func NewJWKSCache(client *http.Client) *JWKSCache {
	c := *client
	c.CheckRedirect = httpsOnlyRedirect
	if c.Timeout == 0 || c.Timeout > FetchTimeout {
		c.Timeout = FetchTimeout
	}
	return &JWKSCache{client: &c, now: time.Now, issuers: map[string]*issuerState{}}
}

// SetClock replaces the cache's clock, for tests that move time.
func (c *JWKSCache) SetClock(now func() time.Time) { c.now = now }

// httpsOnlyRedirect refuses any hop that leaves https or carries credentials.
func httpsOnlyRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if err := CheckHTTPSURL(req.URL); err != nil {
		return err
	}
	return nil
}

// CheckHTTPSURL accepts an absolute https URL with a host and no user info or fragment.
func CheckHTTPSURL(u *url.URL) error {
	if u == nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return ErrInsecureURL
	}
	return nil
}

// Keys returns the issuer's keys matching kid. A set older than CacheTTL is refetched, and a kid
// the set lacks triggers one refetch; either way at most one attempt, successful or not, is made
// per RefreshFloor. When a refetch fails, keys fetched within CacheTTL+StaleGrace are still used.
func (c *JWKSCache) Keys(ctx context.Context, issuer, kid string) ([]PublicKey, error) {
	st := c.state(issuer)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := c.now()
	if st.fetchedAt.IsZero() || now.Sub(st.fetchedAt) >= CacheTTL {
		if err := c.load(ctx, st, issuer, now); err != nil {
			return nil, err
		}
	}
	if found := matching(st.keys, kid); len(found) > 0 {
		return found, nil
	}
	if kid == "" {
		return nil, ErrUnknownKey
	}
	if err := c.load(ctx, st, issuer, now); err != nil {
		return nil, err
	}
	if found := matching(st.keys, kid); len(found) > 0 {
		return found, nil
	}
	return nil, ErrUnknownKey
}

// load refetches st unless an attempt was made within RefreshFloor. It fails only when no usable
// keys remain: never fetched, or older than CacheTTL+StaleGrace.
func (c *JWKSCache) load(ctx context.Context, st *issuerState, issuer string, now time.Time) error {
	if st.attemptAt.IsZero() || now.Sub(st.attemptAt) >= RefreshFloor {
		st.attemptAt = now
		keys, err := c.fetch(ctx, issuer)
		if err == nil {
			st.keys, st.fetchedAt, st.lastErr = keys, now, nil
			return nil
		}
		st.lastErr = fmt.Errorf("%w: %w", ErrJWKSUnavailable, err)
	}
	if !st.fetchedAt.IsZero() && now.Sub(st.fetchedAt) < CacheTTL+StaleGrace {
		return nil
	}
	if st.lastErr != nil {
		return st.lastErr
	}
	return ErrJWKSUnavailable
}

// Forget drops an issuer's cached keys, so an edited policy reads the issuer afresh.
func (c *JWKSCache) Forget(issuer string) {
	c.mu.Lock()
	delete(c.issuers, issuer)
	c.mu.Unlock()
}

// state returns the issuer's entry, creating it on first use.
func (c *JWKSCache) state(issuer string) *issuerState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.issuers[issuer]
	if st == nil {
		st = &issuerState{}
		c.issuers[issuer] = st
	}
	return st
}

func matching(keys []PublicKey, kid string) []PublicKey {
	if kid == "" {
		return keys
	}
	var out []PublicKey
	for _, k := range keys {
		if k.Kid == kid {
			out = append(out, k)
		}
	}
	return out
}

// discovery is the part of the OIDC provider metadata this package reads.
type discovery struct {
	Issuer  string `json:"issuer"`
	JWKSURI string `json:"jwks_uri"`
}

// fetch reads issuer's discovery document, checks it names the same issuer, then reads its JWKS.
func (c *JWKSCache) fetch(ctx context.Context, issuer string) ([]PublicKey, error) {
	base, err := url.Parse(issuer)
	if err != nil {
		return nil, ErrInsecureURL
	}
	if err := CheckHTTPSURL(base); err != nil {
		return nil, err
	}
	var meta discovery
	if err := c.getJSON(ctx, strings.TrimRight(issuer, "/")+"/.well-known/openid-configuration", &meta); err != nil {
		return nil, fmt.Errorf("reading discovery document: %w", err)
	}
	if meta.Issuer != issuer {
		return nil, fmt.Errorf("discovery document names issuer %q", meta.Issuer)
	}
	jwksURL, err := url.Parse(meta.JWKSURI)
	if err != nil {
		return nil, ErrInsecureURL
	}
	if err := CheckHTTPSURL(jwksURL); err != nil {
		return nil, err
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := c.getJSON(ctx, jwksURL.String(), &set); err != nil {
		return nil, fmt.Errorf("reading key set: %w", err)
	}
	keys := make([]PublicKey, 0, len(set.Keys))
	for i, k := range set.Keys {
		if i >= maxKeys {
			break
		}
		if pk, ok := k.publicKey(); ok {
			keys = append(keys, pk)
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("key set holds no usable signing key")
	}
	return keys, nil
}

// getJSON GETs u and decodes at most MaxDocumentSize bytes of a 200 response into out.
func (c *JWKSCache) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if err := CheckHTTPSURL(req.URL); err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { closeutil.Report(resp.Body.Close(), "workload jwks response body") }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxDocumentSize+1))
	if err != nil {
		return err
	}
	if len(body) > MaxDocumentSize {
		return fmt.Errorf("document larger than %d bytes", MaxDocumentSize)
	}
	return json.Unmarshal(body, out)
}

// publicKey converts a signing JWK into a key; encryption keys, small RSA moduli, unknown curves
// and points off the curve are skipped.
func (k jwk) publicKey() (PublicKey, bool) {
	if k.Use != "" && k.Use != "sig" {
		return PublicKey{}, false
	}
	if k.Alg != "" {
		if _, ok := acceptedAlgs[k.Alg]; !ok {
			return PublicKey{}, false
		}
	}
	switch k.Kty {
	case "RSA":
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(e) == 0 || len(e) > 4 {
			return PublicKey{}, false
		}
		exp := int(new(big.Int).SetBytes(e).Int64())
		mod := new(big.Int).SetBytes(n)
		if exp < 3 || mod.BitLen() < minRSABits {
			return PublicKey{}, false
		}
		return PublicKey{Kid: k.Kid, Alg: k.Alg, Key: &rsa.PublicKey{N: mod, E: exp}}, true
	case "EC":
		var curve elliptic.Curve
		size := 0
		switch k.Crv {
		case "P-256":
			curve, size = elliptic.P256(), 32
		case "P-384":
			curve, size = elliptic.P384(), 48
		default:
			return PublicKey{}, false
		}
		x, err1 := base64.RawURLEncoding.DecodeString(k.X)
		y, err2 := base64.RawURLEncoding.DecodeString(k.Y)
		if err1 != nil || err2 != nil || len(x) != size || len(y) != size {
			return PublicKey{}, false
		}
		point := append(append([]byte{4}, x...), y...)
		pub, err := ecdsa.ParseUncompressedPublicKey(curve, point)
		if err != nil {
			return PublicKey{}, false
		}
		return PublicKey{Kid: k.Kid, Alg: k.Alg, Key: pub}, true
	}
	return PublicKey{}, false
}
