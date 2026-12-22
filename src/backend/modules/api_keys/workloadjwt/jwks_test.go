// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workloadjwt

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestUnknownKidRefreshesOnceThenCaches guards key rotation: a token signed by a key published
// after the last fetch triggers one refetch, but not before RefreshFloor has passed, and a known
// kid is served from the cache until CacheTTL.
func TestUnknownKidRefreshesOnceThenCaches(t *testing.T) {
	f := newIssuer(t)
	cache := f.cache()
	clock := time.Now().UTC().Truncate(time.Second)
	cache.SetClock(func() time.Time { return clock })
	good := f.claims(clock)

	if err := verify(t, f, cache, f.sign(t, "RS256", "rsa-1", good, nil), clock); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if got := f.fetches.Load(); got != 1 {
		t.Fatalf("fetches = %d after the first verify, want 1", got)
	}

	f.publish("rsa-2", "ec-2")
	rotated := f.sign(t, "RS256", "rsa-2", good, nil)
	if err := verify(t, f, cache, rotated, clock); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("rotated kid inside the refresh floor: %v, want ErrUnknownKey", err)
	}
	if got := f.fetches.Load(); got != 1 {
		t.Fatalf("fetches = %d; an unknown kid inside the refresh floor must not refetch", got)
	}

	clock = clock.Add(RefreshFloor + time.Second)
	if err := verify(t, f, cache, rotated, clock); err != nil {
		t.Fatalf("rotated kid after the refresh floor: %v, want a refetch and success", err)
	}
	if got := f.fetches.Load(); got != 2 {
		t.Fatalf("fetches = %d after the refresh, want 2", got)
	}
	for range 3 {
		if err := verify(t, f, cache, rotated, clock); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.fetches.Load(); got != 2 {
		t.Fatalf("fetches = %d; a cached kid must not refetch", got)
	}
	clock = clock.Add(CacheTTL + time.Second)
	if _, err := cache.Keys(context.Background(), f.srv.URL, "rsa-2"); err != nil {
		t.Fatal(err)
	}
	if got := f.fetches.Load(); got != 3 {
		t.Fatalf("fetches = %d after the cache TTL, want 3", got)
	}
}

// TestKeySetOnlyOverHTTPS: an http issuer, an http jwks_uri and a redirect off https are all
// refused, and the http destinations are never requested.
func TestKeySetOnlyOverHTTPS(t *testing.T) {
	var plainHits int
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		plainHits++
		writeJSON(t, w, map[string]any{"keys": []any{}})
	}))
	t.Cleanup(plain.Close)

	var tlsURL string
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/http-jwks/.well-known/openid-configuration":
			writeJSON(t, w, map[string]string{"issuer": tlsURL + "/http-jwks", "jwks_uri": plain.URL + "/keys"})
		case "/redirect/.well-known/openid-configuration":
			http.Redirect(w, r, plain.URL+"/discovery", http.StatusFound)
		case "/mismatch/.well-known/openid-configuration":
			writeJSON(t, w, map[string]string{"issuer": "https://elsewhere.example", "jwks_uri": tlsURL + "/keys"})
		case "/huge/.well-known/openid-configuration":
			_, err := w.Write([]byte(`{"issuer":"` + strings.Repeat("a", MaxDocumentSize) + `"}`))
			if err != nil {
				t.Errorf("writing: %v", err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tlsSrv.Close)
	tlsURL = tlsSrv.URL
	cache := NewJWKSCache(tlsSrv.Client())

	for name, issuer := range map[string]string{
		"http issuer":        plain.URL,
		"http jwks_uri":      tlsURL + "/http-jwks",
		"redirect to http":   tlsURL + "/redirect",
		"issuer mismatch":    tlsURL + "/mismatch",
		"oversize discovery": tlsURL + "/huge",
	} {
		if _, err := cache.Keys(context.Background(), issuer, "k"); !errors.Is(err, ErrJWKSUnavailable) {
			t.Errorf("%s: %v, want ErrJWKSUnavailable", name, err)
		}
	}
	if plainHits != 0 {
		t.Fatalf("an http destination was requested %d times", plainHits)
	}
}

// TestFailedFetchesAreThrottledAndStaleKeysServeAnOutage guards the issuer-outage behaviour: a
// failed fetch counts against RefreshFloor like a successful one, keys fetched earlier keep
// verifying for StaleGrace past CacheTTL, and after that the exchange fails closed.
func TestFailedFetchesAreThrottledAndStaleKeysServeAnOutage(t *testing.T) {
	f := newIssuer(t)
	cache := f.cache()
	clock := time.Now().UTC().Truncate(time.Second)
	cache.SetClock(func() time.Time { return clock })
	ctx := context.Background()

	f.fail.Store(true)
	for range 5 {
		if _, err := cache.Keys(ctx, f.srv.URL, "rsa-1"); !errors.Is(err, ErrJWKSUnavailable) {
			t.Fatalf("issuer down, nothing cached: %v, want ErrJWKSUnavailable", err)
		}
	}
	if got := f.fetches.Load(); got != 1 {
		t.Fatalf("fetches = %d; failed attempts inside the refresh floor must not refetch", got)
	}

	f.fail.Store(false)
	clock = clock.Add(RefreshFloor)
	if _, err := cache.Keys(ctx, f.srv.URL, "rsa-1"); err != nil {
		t.Fatalf("issuer back: %v", err)
	}

	f.fail.Store(true)
	clock = clock.Add(CacheTTL + time.Minute)
	if _, err := cache.Keys(ctx, f.srv.URL, "rsa-1"); err != nil {
		t.Fatalf("stale keys within the grace: %v, want them served", err)
	}
	before := f.fetches.Load()
	for range 3 {
		if _, err := cache.Keys(ctx, f.srv.URL, "rsa-9"); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("unknown kid during an outage: %v, want ErrUnknownKey", err)
		}
	}
	if got := f.fetches.Load(); got != before {
		t.Fatalf("an unknown kid refetched %d times inside the refresh floor after a failure", got-before)
	}

	clock = clock.Add(StaleGrace)
	if _, err := cache.Keys(ctx, f.srv.URL, "rsa-1"); !errors.Is(err, ErrJWKSUnavailable) {
		t.Fatalf("keys past CacheTTL+StaleGrace: %v, want ErrJWKSUnavailable", err)
	}
}

// TestConcurrentMissesShareOneFetch: one issuer's cold cache costs one fetch however many
// exchanges arrive at once.
func TestConcurrentMissesShareOneFetch(t *testing.T) {
	f := newIssuer(t)
	cache := f.cache()
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := cache.Keys(context.Background(), f.srv.URL, "rsa-1"); err != nil {
				t.Errorf("Keys: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := f.fetches.Load(); got != 1 {
		t.Fatalf("fetches = %d for 16 concurrent misses, want 1", got)
	}
}
