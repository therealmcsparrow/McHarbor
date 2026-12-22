// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package provider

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
// modules/api_keys/signing.go on the server, which this separate module cannot import; the
// shared test vector in signing_test.go keeps the two in step.
const (
	signatureScheme     = "MCHARBOR-HMAC-SHA256"
	headerSignature     = "X-McHarbor-Signature"
	headerTimestamp     = "X-McHarbor-Timestamp"
	headerNonce         = "X-McHarbor-Nonce"
	headerContentSHA256 = "X-McHarbor-Content-SHA256"
	unsignedPayload     = "UNSIGNED-PAYLOAD"
	// maxSignedBody is the server's buffering cap; only a larger or unsized upload of an
	// allowed type may sign unsignedPayload instead of its hash.
	maxSignedBody int64 = 8 << 20
	keyPrefixLen        = 12
)

// signingTransport signs every request it carries with the key's signing secret.
type signingTransport struct {
	base   http.RoundTripper
	key    string
	secret string
	now    func() time.Time
}

// RoundTrip signs a copy of req, buffering its body to hash it, and sends the copy.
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
// of known length. Only an unsized or large multipart/form-data or application/octet-stream
// upload streams as unsignedPayload; the server refuses that for anything else.
func hashRequestBody(req *http.Request) (string, error) {
	if req.Body == nil || req.Body == http.NoBody {
		return emptyBodyHash(), nil
	}
	if (req.ContentLength <= 0 || req.ContentLength > maxSignedBody) && unsignedUpload(req.Header.Get("Content-Type")) {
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

// signHeaders sets the body hash, the timestamp, a fresh nonce and the signature on h.
func signHeaders(h http.Header, method string, u *url.URL, bodyHash, key, secret string, now time.Time) error {
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return fmt.Errorf("generating a request nonce: %w", err)
	}
	nonce := hex.EncodeToString(nonceBytes)
	stamp := strconv.FormatInt(now.Unix(), 10)
	prefix := key
	if len(prefix) > keyPrefixLen {
		prefix = prefix[:keyPrefixLen]
	}
	canonical, err := canonicalString(prefix, method, u.EscapedPath(), u.RawQuery, stamp, nonce, bodyHash)
	if err != nil {
		return err
	}
	h.Set(headerContentSHA256, bodyHash)
	h.Set(headerTimestamp, stamp)
	h.Set(headerNonce, nonce)
	h.Set(headerSignature, signature(secret, canonical))
	return nil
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

// emptyBodyHash is the hex SHA-256 of an empty body.
func emptyBodyHash() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}
