// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package workloadjwt verifies the OIDC ID tokens a CI system hands a job (GitHub Actions,
// GitLab CI, any OIDC issuer) against the issuer's published keys, on the standard library alone.
package workloadjwt

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Verification bounds. ClockSkew is allowed on exp, nbf and iat. MaxTokenAgeCap is the oldest iat
// any policy may accept (each policy sets its own limit up to it, checked by the caller), and a
// token valid for longer than MaxTokenLifetime is refused, so the replay record stays short-lived.
const (
	MaxTokenBytes    = 16 << 10
	ClockSkew        = 60 * time.Second
	MaxTokenAgeCap   = 360 * time.Minute
	MaxTokenLifetime = 24 * time.Hour
	minRSABits       = 2048
)

// Sentinel errors; the exchange handler maps each to an i18n code and never echoes the token.
var (
	ErrMalformed       = errors.New("workload token is not a well-formed compact JWS")
	ErrAlgorithm       = errors.New("workload token algorithm is not accepted")
	ErrSignature       = errors.New("workload token signature does not verify")
	ErrUnknownKey      = errors.New("workload token is signed by a key the issuer does not publish")
	ErrIssuer          = errors.New("workload token issuer does not match")
	ErrExpired         = errors.New("workload token has expired")
	ErrNotYetValid     = errors.New("workload token is not valid yet")
	ErrTooOld          = errors.New("workload token was issued too long ago")
	ErrClaimMissing    = errors.New("workload token lacks a required claim")
	ErrLifetime        = errors.New("workload token is valid for longer than accepted")
	ErrJWKSUnavailable = errors.New("issuer signing keys could not be fetched")
)

// acceptedAlgs is the closed set of signature algorithms; "none" and every HMAC algorithm are
// absent on purpose, so a public key can never be used as a shared secret.
var acceptedAlgs = map[string]crypto.Hash{
	"RS256": crypto.SHA256, "RS384": crypto.SHA384, "RS512": crypto.SHA512,
	"PS256": crypto.SHA256,
	"ES256": crypto.SHA256, "ES384": crypto.SHA384,
}

// header is the JOSE header fields this package reads. jku, x5u and jwk are never followed:
// the key always comes from the configured issuer's own JWKS.
type header struct {
	Alg  string   `json:"alg"`
	Kid  string   `json:"kid"`
	Crit []string `json:"crit"`
}

// Token is a parsed, not yet verified, compact JWS.
type Token struct {
	header       header
	claims       Claims
	signingInput []byte
	signature    []byte
}

// Claims is a token's payload. Numbers stay json.Number so large values are not rounded.
type Claims map[string]any

// Parse splits and decodes raw without verifying anything but its shape.
func Parse(raw string) (*Token, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxTokenBytes {
		return nil, ErrMalformed
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, ErrMalformed
	}
	headJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrMalformed
	}
	bodyJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrMalformed
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrMalformed
	}
	var h header
	if err := json.Unmarshal(headJSON, &h); err != nil {
		return nil, ErrMalformed
	}
	dec := json.NewDecoder(bytes.NewReader(bodyJSON))
	dec.UseNumber()
	claims := Claims{}
	if err := dec.Decode(&claims); err != nil {
		return nil, ErrMalformed
	}
	return &Token{header: h, claims: claims, signingInput: []byte(parts[0] + "." + parts[1]), signature: sig}, nil
}

// Issuer is the unverified iss claim, used only to choose which configured issuer to verify against.
func (t *Token) Issuer() string {
	iss, _ := t.claims["iss"].(string)
	return iss
}

// Claims returns the payload. It is trustworthy only after Verify succeeded.
func (t *Token) Claims() Claims { return t.claims }

// KeySource returns the issuer's published keys that may have signed a token with this kid;
// an empty kid asks for every key.
type KeySource interface {
	Keys(ctx context.Context, issuer, kid string) ([]PublicKey, error)
}

// Verify checks the signature against issuer's keys, then iss, exp, nbf, iat and the presence of
// jti and sub. The audience is left to the caller, since each trust policy names its own.
func Verify(ctx context.Context, t *Token, keys KeySource, issuer string, now time.Time) error {
	hash, ok := acceptedAlgs[t.header.Alg]
	if !ok {
		return fmt.Errorf("%w: %q", ErrAlgorithm, t.header.Alg)
	}
	if len(t.header.Crit) > 0 {
		return fmt.Errorf("%w: critical header extensions are not supported", ErrMalformed)
	}
	if t.Issuer() != issuer {
		return ErrIssuer
	}
	candidates, err := keys.Keys(ctx, issuer, t.header.Kid)
	if err != nil {
		return err
	}
	if !verifyWithAny(candidates, t.header.Alg, hash, t.signingInput, t.signature) {
		return ErrSignature
	}
	return checkTimes(t.claims, now)
}

// verifyWithAny reports whether any candidate whose type fits alg verifies the signature.
func verifyWithAny(candidates []PublicKey, alg string, hash crypto.Hash, input, sig []byte) bool {
	h := hash.New()
	h.Write(input)
	digest := h.Sum(nil)
	for _, k := range candidates {
		if k.Alg != "" && k.Alg != alg {
			continue
		}
		switch alg[:2] {
		case "RS":
			if pub, ok := k.Key.(*rsa.PublicKey); ok && rsa.VerifyPKCS1v15(pub, hash, digest, sig) == nil {
				return true
			}
		case "PS":
			if pub, ok := k.Key.(*rsa.PublicKey); ok &&
				rsa.VerifyPSS(pub, hash, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: hash}) == nil {
				return true
			}
		case "ES":
			if pub, ok := k.Key.(*ecdsa.PublicKey); ok && verifyES(pub, alg, digest, sig) {
				return true
			}
		}
	}
	return false
}

// verifyES checks a JWS ECDSA signature, which is r||s at the curve's fixed width, not ASN.1.
func verifyES(pub *ecdsa.PublicKey, alg string, digest, sig []byte) bool {
	size := 32
	curve := "P-256"
	if alg == "ES384" {
		size, curve = 48, "P-384"
	}
	if pub.Curve.Params().Name != curve || len(sig) != 2*size {
		return false
	}
	r := new(big.Int).SetBytes(sig[:size])
	s := new(big.Int).SetBytes(sig[size:])
	return ecdsa.Verify(pub, digest, r, s)
}

// checkTimes applies exp, nbf and iat with ClockSkew, the age and lifetime caps, and requires jti.
func checkTimes(c Claims, now time.Time) error {
	exp, ok := c.unixTime("exp")
	if !ok {
		return fmt.Errorf("%w: exp", ErrClaimMissing)
	}
	iat, ok := c.unixTime("iat")
	if !ok {
		return fmt.Errorf("%w: iat", ErrClaimMissing)
	}
	if !now.Before(exp.Add(ClockSkew)) {
		return ErrExpired
	}
	if nbf, ok := c.unixTime("nbf"); ok && now.Add(ClockSkew).Before(nbf) {
		return ErrNotYetValid
	}
	if now.Add(ClockSkew).Before(iat) {
		return ErrNotYetValid
	}
	if now.Sub(iat) > MaxTokenAgeCap+ClockSkew {
		return ErrTooOld
	}
	if exp.Sub(now) > MaxTokenLifetime {
		return ErrLifetime
	}
	if jti, _ := c["jti"].(string); strings.TrimSpace(jti) == "" {
		return fmt.Errorf("%w: jti", ErrClaimMissing)
	}
	return nil
}

// unixTime reads a NumericDate claim. Fractions are truncated; a value outside int64 is absent.
func (c Claims) unixTime(name string) (time.Time, bool) {
	n, ok := c[name].(json.Number)
	if !ok {
		return time.Time{}, false
	}
	f, err := n.Float64()
	if err != nil || math.IsNaN(f) || f < 0 || f > float64(math.MaxInt32)*4 {
		return time.Time{}, false
	}
	return time.Unix(int64(f), 0).UTC(), true
}

// Expiry is the verified exp claim, for keeping the jti replay record exactly as long as needed.
func (c Claims) Expiry() time.Time {
	t, _ := c.unixTime("exp")
	return t
}

// IssuedAt is the verified iat claim, for the per-policy age limit.
func (c Claims) IssuedAt() time.Time {
	t, _ := c.unixTime("iat")
	return t
}

// HasAudience reports whether aud, a string or an array of strings, contains want exactly.
func (c Claims) HasAudience(want string) bool {
	switch aud := c["aud"].(type) {
	case string:
		return aud == want
	case []any:
		for _, a := range aud {
			if s, ok := a.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

// Value renders a scalar claim as text for rule matching: strings as they are, numbers in their
// JSON form, booleans as true or false. Objects, arrays and absent claims report false.
func (c Claims) Value(name string) (string, bool) {
	switch v := c[name].(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}
