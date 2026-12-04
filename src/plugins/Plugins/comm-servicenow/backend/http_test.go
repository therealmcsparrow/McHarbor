// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestRetryAfterAndTokenRefresh(t *testing.T) {
	var tokenCalls, apiCalls atomic.Int32
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oauth_token.do":
			n := tokenCalls.Add(1)
			if r.FormValue("grant_type") != "client_credentials" {
				t.Errorf("grant_type = %q", r.FormValue("grant_type"))
			}
			write(t, w, `{"access_token":"tok`+strconv.Itoa(int(n))+`","expires_in":1800,"token_type":"Bearer"}`)
		case strings.HasPrefix(r.URL.Path, "/api/now/table/incident"):
			n := apiCalls.Add(1)
			if got, want := r.Header.Get("Authorization"), "Bearer tok"+strconv.Itoa(int(tokenCalls.Load())); got != want {
				t.Errorf("call %d Authorization = %q, want %q", n, got, want)
			}
			if n == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Retry-After", "17")
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}), map[string]string{"auth_type": "oauth", "client_id": "cid", "client_secret": "csecret"})

	err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil)
	var ra *incident.RetryAfterError
	if !errors.As(err, &ra) || ra.After != 17*time.Second {
		t.Fatalf("want RetryAfterError{17s}, got %v", err)
	}
	if !errors.Is(err, incident.ErrRetryable) {
		t.Fatal("RetryAfterError must be retryable")
	}
	if tokenCalls.Load() != 2 || apiCalls.Load() != 2 {
		t.Fatalf("a 401 must refresh the token and retry exactly once: token calls %d, api calls %d", tokenCalls.Load(), apiCalls.Load())
	}
}

func TestTokenIsCachedAcrossCalls(t *testing.T) {
	var tokenCalls atomic.Int32
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth_token.do" {
			tokenCalls.Add(1)
			write(t, w, `{"access_token":"tok","expires_in":1800}`)
			return
		}
		write(t, w, `{"result":[]}`)
	}), map[string]string{"auth_type": "oauth", "client_id": "cid", "client_secret": "csecret"})
	for range 3 {
		if err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("token must be cached, minted %d times", tokenCalls.Load())
	}
}

func TestPersistentUnauthorizedDoesNotLoop(t *testing.T) {
	var apiCalls atomic.Int32
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth_token.do" {
			write(t, w, `{"access_token":"tok","expires_in":1800}`)
			return
		}
		apiCalls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}), map[string]string{"auth_type": "oauth", "client_id": "cid", "client_secret": "csecret"})
	err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("a rejected credential is a permanent operator error, got %v", err)
	}
	if apiCalls.Load() != 2 {
		t.Fatalf("one retry only, got %d api calls", apiCalls.Load())
	}
}

func TestOAuthFailureHidesSecret(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		write(t, w, `{"error":"access_denied","error_description":"bad csecret"}`)
	}), map[string]string{"auth_type": "oauth", "client_id": "cid", "client_secret": "csecret"})
	err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || strings.Contains(err.Error(), "csecret") {
		t.Fatalf("want operator error without the secret, got %v", err)
	}
}

func TestStatusClassification(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		retryable bool
		operator  bool
		notFound  bool
	}{
		{"unauthorized", 401, ``, false, true, false},
		{"forbidden", 403, `{"error":{"message":"ACL"}}`, false, true, false},
		{"not found", 404, ``, false, false, true},
		{"server", 503, ``, true, false, false},
		{"rate limited without header", 429, ``, true, false, false},
		{"bad request", 400, `{"error":{"message":"Invalid field"}}`, false, true, false},
		{"conflict", 409, ``, false, true, false},
	}
	for _, tc := range cases {
		c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			write(t, w, tc.body)
		}), nil)
		err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil)
		if err == nil {
			t.Fatalf("%s: want an error", tc.name)
		}
		if errors.Is(err, incident.ErrRetryable) != tc.retryable || errors.Is(err, incident.ErrOperatorMessage) != tc.operator || errors.Is(err, incident.ErrNotFound) != tc.notFound {
			t.Errorf("%s: retryable=%v operator=%v notFound=%v for %v", tc.name,
				errors.Is(err, incident.ErrRetryable), errors.Is(err, incident.ErrOperatorMessage), errors.Is(err, incident.ErrNotFound), err)
		}
	}
}

func TestRedirectIsRefused(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
	}), nil)
	err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil)
	if !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("a redirect must be a permanent operator error, got %v", err)
	}
}

func TestVendorMessageIsSanitised(t *testing.T) {
	c, cfg := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		write(t, w, `{"error":{"message":"bad login s3cret-pw","detail":"Bearer abc.def\nnext"}}`)
	}), nil)
	err := c.doJSON(context.Background(), cfgMust(t, cfg), http.MethodGet, "/api/now/table/incident", nil, nil)
	if err == nil || strings.Contains(err.Error(), "s3cret-pw") || strings.Contains(err.Error(), "abc.def") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("vendor text must be redacted and flattened: %v", err)
	}
}

func TestSanitizeStripsSecrets(t *testing.T) {
	got := sanitize(`Invalid user mch pw s3cret-pw Bearer abc.def`, "s3cret-pw")
	if strings.Contains(got, "s3cret-pw") || strings.Contains(got, "abc.def") {
		t.Fatalf("secret survived: %q", got)
	}
	if long := sanitize(strings.Repeat("x", 1000)); len([]rune(long)) > maxOperatorText+1 {
		t.Fatalf("text not capped: %d", len([]rune(long)))
	}
}
