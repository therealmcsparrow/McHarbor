// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Header names of a signed request. Go canonicalises them on read, so any case is accepted.
const (
	HeaderSignature     = "X-McHarbor-Signature"
	HeaderTimestamp     = "X-McHarbor-Timestamp"
	HeaderNonce         = "X-McHarbor-Nonce"
	HeaderContentSHA256 = "X-McHarbor-Content-SHA256"
)

// UnsignedPayload is signed in place of the body hash for an upload too large to buffer.
const UnsignedPayload = "UNSIGNED-PAYLOAD"

// SignatureScheme is the first line of the canonical string; a later scheme changes it and
// the header's v1= prefix together, so a v1 signature can never verify as anything else.
const SignatureScheme = "MCHARBOR-HMAC-SHA256"

// signatureVersionPrefix is the only signature version this server verifies.
const signatureVersionPrefix = "v1="

// SignatureWindow is how far a request's timestamp may be from the server clock, either way,
// and so how long a nonce must be remembered.
const SignatureWindow = 300 * time.Second

// MaxSignedBody is the largest body the server buffers to hash. A larger or streamed upload
// signs UnsignedPayload instead and relies on TLS for its bytes.
const MaxSignedBody int64 = 8 << 20

// signingSecretPrefix marks a signing secret so it is never mistaken for the key itself.
const signingSecretPrefix = "mchs_"

// Nonce length bounds; the alphabet is checked by validNonce.
const (
	minNonceLen = 16
	maxNonceLen = 128
)

// Reasons a signed request is refused. Each maps to one i18n code and is the reason the
// audit row records, so none of them ever carries the signature, nonce or secret.
var (
	ErrSignatureRequired    = errors.New("signature required")
	ErrSignatureMalformed   = errors.New("signature headers malformed")
	ErrSignatureStale       = errors.New("signature timestamp outside the window")
	ErrSignatureInvalid     = errors.New("signature does not match")
	ErrSignatureReplayed    = errors.New("signature nonce already used")
	ErrSignatureBodyTooBig  = errors.New("body too large to sign")
	ErrSigningUnavailable   = errors.New("signing secrets need the encryption service")
	errSigningSecretCorrupt = errors.New("stored signing secret is not usable")
)

// SignedParts is what a client signs, already extracted from the request.
type SignedParts struct {
	// KeyPrefix is the first 12 characters of the Bearer key, which binds the signature to it.
	KeyPrefix string
	Method    string
	Path      string
	RawQuery  string
	Timestamp string
	Nonce     string
	BodyHash  string
}

// CanonicalString builds the newline-joined string both sides sign. It returns an error only
// for a query string that does not parse, which no honest client sends.
func CanonicalString(p SignedParts) (string, error) {
	query, err := CanonicalQuery(p.RawQuery)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{
		SignatureScheme,
		p.KeyPrefix,
		strings.ToUpper(p.Method),
		p.Path,
		query,
		p.Timestamp,
		p.Nonce,
		p.BodyHash,
	}, "\n"), nil
}

// CanonicalQuery percent-encodes every key and value per RFC 3986, joins each pair with '=',
// and sorts the pairs by encoded key only, stably, so a repeated key keeps its values in the
// order they were sent: a handler reading the first value sees the one that was signed.
// and sorts the pairs byte-wise, so any language's plain string sort reproduces it.
func CanonicalQuery(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "", fmt.Errorf("%w: query string does not parse", ErrSignatureMalformed)
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	// Sorting the distinct encoded keys and emitting each key's values in their parsed order is
	// a stable sort by key; url.ParseQuery keeps a key's values in request order.
	encoded := make(map[string]string, len(keys))
	for _, k := range keys {
		encoded[k] = rfc3986Escape(k)
	}
	sort.Slice(keys, func(i, j int) bool { return encoded[keys[i]] < encoded[keys[j]] })
	pairs := make([]string, 0, len(values))
	for _, k := range keys {
		for _, v := range values[k] {
			pairs = append(pairs, encoded[k]+"="+rfc3986Escape(v))
		}
	}
	return strings.Join(pairs, "&"), nil
}

// rfc3986Escape leaves the unreserved set as is and writes every other byte as upper-case %XX.
func rfc3986Escape(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '.', c == '_', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&0x0f])
		}
	}
	return b.String()
}

// Sign returns the header value for canonical under secret: "v1=" and the lower-case hex HMAC.
func Sign(secret, canonical string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	return signatureVersionPrefix + hex.EncodeToString(mac.Sum(nil))
}

// verifySignature compares header against the expected HMAC in constant time.
func verifySignature(secret, canonical, header string) error {
	if !strings.HasPrefix(header, signatureVersionPrefix) {
		return fmt.Errorf("%w: unsupported signature version", ErrSignatureMalformed)
	}
	got, err := hex.DecodeString(strings.TrimPrefix(header, signatureVersionPrefix))
	if err != nil || len(got) != sha256.Size {
		return fmt.Errorf("%w: signature is not 64 hex characters", ErrSignatureMalformed)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return ErrSignatureInvalid
	}
	return nil
}

// checkTimestamp parses unix seconds and refuses one more than SignatureWindow from now.
func checkTimestamp(raw string, now time.Time) (time.Time, error) {
	if raw == "" {
		return time.Time{}, fmt.Errorf("%w: missing timestamp", ErrSignatureMalformed)
	}
	secs, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: timestamp is not unix seconds", ErrSignatureMalformed)
	}
	ts := time.Unix(secs, 0).UTC()
	skew := now.Sub(ts)
	if skew > SignatureWindow || skew < -SignatureWindow {
		return time.Time{}, ErrSignatureStale
	}
	return ts, nil
}

// validNonce accepts 16 to 128 characters of A-Z, a-z, 0-9, '_' and '-'.
func validNonce(n string) bool {
	if len(n) < minNonceLen || len(n) > maxNonceLen {
		return false
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		if ('A' > c || c > 'Z') && ('a' > c || c > 'z') && ('0' > c || c > '9') && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// unsignedPayloadAllowed reports whether a request may sign UnsignedPayload: only an upload
// (multipart/form-data or application/octet-stream) the server would refuse to buffer. A JSON
// command is always hashed, so its body can never be swapped under a valid signature.
func unsignedPayloadAllowed(contentType string, contentLength int64) bool {
	if contentLength >= 0 && contentLength <= MaxSignedBody {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mediaType == "multipart/form-data" || mediaType == "application/octet-stream"
}

// keyPrefixLen is how many leading characters of the key the canonical string carries: the
// stored key_prefix without its trailing "...".
const keyPrefixLen = 12

// validBodyHash accepts 64 hex characters.
func validBodyHash(h string) bool {
	if len(h) != 2*sha256.Size {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil
}

// newSigningSecret mints a 32-byte random signing secret, shown to its owner once.
func newSigningSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := randRead(b); err != nil {
		return "", fmt.Errorf("generating signing secret: %w", err)
	}
	return signingSecretPrefix + hex.EncodeToString(b), nil
}

// emptyBodyHash is the hex SHA-256 of an empty body.
func emptyBodyHash() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}
