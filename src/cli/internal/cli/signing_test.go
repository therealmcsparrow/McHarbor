// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestSigningMatchesTheServerVector pins the CLI to the worked example the server's own test
// and the how-to page use, so the two implementations cannot drift apart.
func TestSigningMatchesTheServerVector(t *testing.T) {
	canonical, err := canonicalString("mch_0123abcd", "post", "/api/stacks/web/deploy", "env=prod&b=2&a=hello%20world&a=1",
		"1766361600", "0123456789abcdef", emptyBodyHash())
	if err != nil {
		t.Fatal(err)
	}
	got := signature("mchs_0000000000000000000000000000000000000000000000000000000000000000", canonical)
	if want := "v1=f714f76083f7b698bb99491863b461b8b42482709c03a23370b69a42df6a3720"; got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
}

// TestCanonicalQueryKeepsValueOrder mirrors the server: pairs sort by key only.
func TestCanonicalQueryKeepsValueOrder(t *testing.T) {
	got, err := canonicalQuery("tag=b&env=x&tag=a")
	if err != nil {
		t.Fatal(err)
	}
	if want := "env=x&tag=b&tag=a"; got != want {
		t.Fatalf("canonicalQuery = %q, want %q", got, want)
	}
}

// TestSigningTransportSignsWhatTheServerSees sends requests through the transport and checks
// each against the headers and body the server actually received, the way the server does.
func TestSigningTransportSignsWhatTheServerSees(t *testing.T) {
	const key, secret = "mch_abcdef0123456789", "mchs_test"
	var (
		mu       sync.Mutex
		failures []string
		hashes   = map[string]string{}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			failures = append(failures, "reading body: "+err.Error())
		}
		signed := r.Header.Get(headerContentSHA256)
		hashes[r.URL.Path] = signed
		if signed != unsignedPayload {
			sum := sha256.Sum256(body)
			if hex.EncodeToString(sum[:]) != signed {
				failures = append(failures, "body hash mismatch for "+r.URL.Path)
			}
		}
		canonical, cerr := canonicalString(key[:12], r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get(headerTimestamp), r.Header.Get(headerNonce), signed)
		if cerr != nil || r.Header.Get(headerSignature) != signature(secret, canonical) {
			failures = append(failures, r.Method+" "+r.URL.String())
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := &http.Client{Transport: &signingTransport{base: http.DefaultTransport, key: key, secret: secret, now: time.Now}}
	send := func(req *http.Request) {
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}
	newReq := func(method, target, contentType string, body io.Reader) *http.Request {
		req, err := http.NewRequest(method, srv.URL+target, body)
		if err != nil {
			t.Fatal(err)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		return req
	}
	send(newReq(http.MethodGet, "/get?env=a%20b&z=1&a=2", "", nil))
	send(newReq(http.MethodPost, "/json", "application/json", strings.NewReader(`{"pull":true}`)))
	// An unsized JSON stream (ContentLength 0, a real body) is buffered and hashed, never unsigned.
	send(newReq(http.MethodPost, "/json-stream", "application/json", io.MultiReader(strings.NewReader(`{"a":1}`))))
	// An unsized upload of an allowed type streams as UNSIGNED-PAYLOAD.
	upload := newReq(http.MethodPut, "/upload", "application/octet-stream", io.MultiReader(bytes.NewReader(make([]byte, 1024))))
	send(upload)
	if upload.Header.Get(headerContentSHA256) != "" {
		t.Error("the transport mutated the caller's request headers")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(failures) > 0 {
		t.Fatalf("server could not verify: %v", failures)
	}
	if hashes["/upload"] != unsignedPayload || hashes["/json-stream"] == unsignedPayload || hashes["/json-stream"] == "" {
		t.Fatalf("body hash modes = %v", hashes)
	}
}

// TestWriteSecretFileRefusesAnExistingFile guards token exchange's secret output: the child's
// signing secret only ever goes into a file this process created.
func TestWriteSecretFileRefusesAnExistingFile(t *testing.T) {
	path := t.TempDir() + "/child.secret"
	if err := writeSecretFile(path, "mchs_x"); err != nil {
		t.Fatal(err)
	}
	if err := writeSecretFile(path, "mchs_y"); err == nil {
		t.Fatal("an existing file was overwritten")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "mchs_x" {
		t.Fatalf("file = %q, %v", raw, err)
	}
}
