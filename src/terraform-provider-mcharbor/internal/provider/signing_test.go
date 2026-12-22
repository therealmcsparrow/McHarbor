// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestSigningMatchesTheServerVector pins the provider to the worked example the server's test,
// the CLI's test and the how-to page share.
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

// TestProviderClientSignsWithASecret checks a real client call is signed the way the server
// verifies it when a signing secret is configured, and carries no signature without one.
func TestProviderClientSignsWithASecret(t *testing.T) {
	const key, secret = "mch_abcdef0123456789", "mchs_test"
	var (
		mu       sync.Mutex
		failures []string
		signed   int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			failures = append(failures, err.Error())
		}
		if r.Header.Get(headerSignature) != "" {
			signed++
			hash := r.Header.Get(headerContentSHA256)
			sum := sha256.Sum256(body)
			if hash != hex.EncodeToString(sum[:]) {
				failures = append(failures, "body hash mismatch")
			}
			canonical, cerr := canonicalString(key[:12], r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get(headerTimestamp), r.Header.Get(headerNonce), hash)
			if cerr != nil || r.Header.Get(headerSignature) != signature(secret, canonical) {
				failures = append(failures, r.Method+" "+r.URL.String())
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, werr := w.Write([]byte(`{"success":true,"data":[]}`))
		if werr != nil {
			failures = append(failures, werr.Error())
		}
	}))
	defer srv.Close()

	for _, secretUsed := range []string{secret, ""} {
		c, err := newClient(srv.URL, key, secretUsed, false, "test")
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.ApiKeysList(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := resp.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(failures) > 0 {
		t.Fatalf("server could not verify: %v", failures)
	}
	if signed != 1 {
		t.Fatalf("%d signed requests, want 1 (with the secret) and none without", signed)
	}
}
