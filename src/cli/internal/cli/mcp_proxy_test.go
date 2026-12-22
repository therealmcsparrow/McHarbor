// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// TestMCPProxySignsAndFencesToTheEndpoint guards the MCP signing proxy: a request to /api/mcp
// reaches the server with the key and a signature the server would verify, the client's own
// cookie never travels, and any other path is refused locally.
func TestMCPProxySignsAndFencesToTheEndpoint(t *testing.T) {
	const key, secret = "mch_abcdef0123456789", "mchs_proxy"
	var (
		mu       sync.Mutex
		failures []string
		hits     int
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		hits++
		body, err := io.ReadAll(r.Body)
		if err != nil {
			failures = append(failures, err.Error())
		}
		sum := sha256.Sum256(body)
		hash := r.Header.Get(headerContentSHA256)
		canonical, cerr := canonicalString(key[:12], r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get(headerTimestamp), r.Header.Get(headerNonce), hash)
		switch {
		case r.URL.Path != "/api/mcp":
			failures = append(failures, "forwarded path "+r.URL.Path)
		case r.Header.Get("Authorization") != "Bearer "+key:
			failures = append(failures, "missing key")
		case r.Header.Get("Cookie") != "":
			failures = append(failures, "cookie forwarded")
		case hash != hex.EncodeToString(sum[:]):
			failures = append(failures, "body hash mismatch")
		case cerr != nil || r.Header.Get(headerSignature) != signature(secret, canonical):
			failures = append(failures, "signature does not verify")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	a, err := newAPI(&Target{URL: upstream.URL, APIKey: key, SigningSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	h, err := newMCPProxy(a)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(h)
	defer proxy.Close()

	req, err := http.NewRequest(http.MethodPost, proxy.URL+"/api/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "mcharbor_session=someone-elses")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	other, err := http.Get(proxy.URL + "/api/api-keys")
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if other.StatusCode != http.StatusNotFound {
		t.Errorf("a path outside /api/mcp answered %d, want 404", other.StatusCode)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(failures) > 0 || hits != 1 {
		t.Fatalf("upstream saw %d requests, failures %v", hits, failures)
	}
}

// TestMCPProxyListensOnLoopbackOnly guards the listen address check.
func TestMCPProxyListensOnLoopbackOnly(t *testing.T) {
	for addr, ok := range map[string]bool{"127.0.0.1:8765": true, "[::1]:8765": true, "localhost:1": true, "0.0.0.0:8765": false, "192.0.2.4:80": false, "nonsense": false} {
		if err := requireLoopback(addr); (err == nil) != ok {
			t.Errorf("requireLoopback(%q) = %v, want ok=%v", addr, err, ok)
		}
	}
}
