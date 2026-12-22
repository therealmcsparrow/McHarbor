// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The request-signing scheme of an API key that requires signed requests. It mirrors
// modules/api_keys/signing.go on the server, which this separate module cannot import.
const (
	signatureScheme     = "MCHARBOR-HMAC-SHA256"
	headerSignature     = "X-McHarbor-Signature"
	headerTimestamp     = "X-McHarbor-Timestamp"
	headerNonce         = "X-McHarbor-Nonce"
	headerContentSHA256 = "X-McHarbor-Content-SHA256"
	unsignedPayload     = "UNSIGNED-PAYLOAD"
	// maxSignedBody is the server's buffering cap; a larger or streamed body signs
	// unsignedPayload instead.
	maxSignedBody int64 = 8 << 20
)

// signingTransport signs every request it carries with the key's signing secret.
type signingTransport struct {
	base   http.RoundTripper
	key    string
	secret string
	now    func() time.Time
}

// RoundTrip signs a copy of req, buffering a body to hash it unless it is an unsized or large
// upload, and sends the copy.
func (t *signingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	bodyHash, err := hashRequestBody(out)
	if err != nil {
		return nil, err
	}
	if err := signHeaders(out.Header, out.Method, out.URL, bodyHash, t.key, t.secret, t.now()); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(out)
}

// hashRequestBody returns the body's hex SHA-256 and replaces the body with a re-readable copy
// of known length. Only an upload (multipart/form-data or application/octet-stream) that is
// unsized or over the server's cap streams as unsignedPayload; the server refuses that for
// anything else. A non-nil body with ContentLength 0 is an unsized stream, not an empty one.
func hashRequestBody(req *http.Request) (string, error) {
	if req.Body == nil || req.Body == http.NoBody {
		return emptyBodyHash(), nil
	}
	unsized := req.ContentLength <= 0
	if (unsized || req.ContentLength > maxSignedBody) && unsignedUpload(req.Header.Get("Content-Type")) {
		return unsignedPayload, nil
	}
	buf, err := io.ReadAll(req.Body)
	if cerr := req.Body.Close(); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("reading the request body to sign it: %w", err)
	}
	req.Body = io.NopCloser(bytes.NewReader(buf))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(buf)), nil }
	req.ContentLength = int64(len(buf))
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:]), nil
}

// unsignedUpload reports whether contentType is one the server accepts unsignedPayload for.
func unsignedUpload(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mediaType == "multipart/form-data" || mediaType == "application/octet-stream")
}

// signHeaders sets the body hash, the timestamp, a fresh nonce and the signature on h for one
// request made with key.
func signHeaders(h http.Header, method string, u *url.URL, bodyHash, key, secret string, now time.Time) error {
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return fmt.Errorf("generating a request nonce: %w", err)
	}
	nonce := hex.EncodeToString(nonceBytes)
	stamp := strconv.FormatInt(now.Unix(), 10)
	canonical, err := canonicalString(keyPrefix(key), method, u.EscapedPath(), u.RawQuery, stamp, nonce, bodyHash)
	if err != nil {
		return err
	}
	h.Set(headerContentSHA256, bodyHash)
	h.Set(headerTimestamp, stamp)
	h.Set(headerNonce, nonce)
	h.Set(headerSignature, signature(secret, canonical))
	return nil
}

// keyPrefix is the key's first 12 characters, the line that binds a signature to its key.
func keyPrefix(key string) string {
	if len(key) < 12 {
		return key
	}
	return key[:12]
}

// canonicalString is the newline-joined string the server verifies.
func canonicalString(prefix, method, path, rawQuery, stamp, nonce, bodyHash string) (string, error) {
	query, err := canonicalQuery(rawQuery)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{signatureScheme, prefix, strings.ToUpper(method), path, query, stamp, nonce, bodyHash}, "\n"), nil
}

// signature is the header value: "v1=" and the lower-case hex HMAC-SHA256 of canonical.
func signature(secret, canonical string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

// canonicalQuery percent-encodes each key and value per RFC 3986 and sorts the pairs by encoded
// key only, keeping a repeated key's values in the order they were sent.
func canonicalQuery(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "", fmt.Errorf("signing: the query string does not parse: %w", err)
	}
	encoded := make(map[string]string, len(values))
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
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

// rfc3986Escape leaves A-Z a-z 0-9 - . _ ~ as is and writes every other byte as %XX.
func rfc3986Escape(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0x0f])
	}
	return b.String()
}

// emptyBodyHash is the hex SHA-256 of an empty body, signed for a request that has none.
func emptyBodyHash() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}

// baseTransport returns the *http.Transport under rt, looking through the signing wrapper, so
// a WebSocket dial keeps the CA file and TLS settings; nil when there is none.
func baseTransport(rt http.RoundTripper) *http.Transport {
	if s, ok := rt.(*signingTransport); ok {
		rt = s.base
	}
	t, _ := rt.(*http.Transport)
	return t
}
