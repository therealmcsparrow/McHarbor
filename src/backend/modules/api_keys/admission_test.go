// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/apikeyusage"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/httpx"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type captureSink struct{ events []apikeyusage.Event }

func (c *captureSink) Record(e apikeyusage.Event) { c.events = append(c.events, e) }

// bearerChain is the production Bearer middleware with this module's admission registered,
// resolving the client through the real trusted-proxy resolver (proxy 10.9.0.0/16).
func bearerChain(t *testing.T, database *sql.DB, svc *Service, sink *captureSink) http.Handler {
	t.Helper()
	resolver, err := httpx.NewClientAddressResolver([]string{"10.9.0.0/16"})
	if err != nil {
		t.Fatal(err)
	}
	clientIP := func(r *http.Request) string { return resolver.Resolve(r).ClientIP }
	reg := rbac.NewAPIKeyAdmissionRegistry()
	if err := reg.Register(admissionName, svc.Admission(clientIP)); err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return rbac.APIKeyMiddleware(database, auth.NewService(database), &rbac.UsageRecording{Sink: sink}, reg)(next)
}

func bearerStatus(h http.Handler, token, peer, xff string) int {
	req := httptest.NewRequest(http.MethodGet, "/api/stacks", nil)
	req.RemoteAddr = peer
	req.Header.Set("Authorization", "Bearer "+token)
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// TestAllowListHonoursTrustedProxiesAndIgnoresSpoofedHeaders guards the address the check
// judges: the socket peer, or a forwarded address only when a trusted proxy sent it.
func TestAllowListHonoursTrustedProxiesAndIgnoresSpoofedHeaders(t *testing.T) {
	database, svc := exchangeFixture(t)
	key := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}, AllowedCIDRs: []string{"203.0.113.0/24", "2001:db8::/32"}})
	open := mustCreate(t, svc, &CreateAPIKeyInput{Name: "open", Scopes: []string{"stacks.view"}})
	sink := &captureSink{}
	h := bearerChain(t, database, svc, sink)

	cases := []struct {
		name, peer, xff string
		want            int
	}{
		{"direct, inside", "203.0.113.5:4000", "", http.StatusNoContent},
		{"direct, outside", "198.51.100.1:4000", "", http.StatusForbidden},
		{"spoofed header from an untrusted peer", "198.51.100.1:4000", "203.0.113.5", http.StatusForbidden},
		{"trusted proxy forwarding an inside client", "10.9.0.2:4000", "203.0.113.5", http.StatusNoContent},
		{"trusted proxy forwarding an outside client", "10.9.0.2:4000", "198.51.100.1", http.StatusForbidden},
		{"trusted proxy, forged left-most entry", "10.9.0.2:4000", "203.0.113.5, 198.51.100.1", http.StatusForbidden},
		{"ipv6 inside", "[2001:db8::9]:4000", "", http.StatusNoContent},
		{"ipv6 outside", "[2001:db9::9]:4000", "", http.StatusForbidden},
	}
	for _, c := range cases {
		if got := bearerStatus(h, key.Key, c.peer, c.xff); got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
	if got := bearerStatus(h, open.Key, "198.51.100.1:4000", ""); got != http.StatusNoContent {
		t.Errorf("a key with no list must work from anywhere, got %d", got)
	}
	denied := 0
	for _, e := range sink.events {
		if e.Outcome == apikeyusage.OutcomeIPDenied && e.StatusCode == http.StatusForbidden && e.APIKeyID == key.ID {
			denied++
		}
	}
	if denied != 5 {
		t.Fatalf("recorded %d ip_denied events, want 5", denied)
	}
}

// TestChildKeyDiesWithItsParent guards the middleware-time parent check independently of the
// revoke cascade: the parent is switched off, expired, deleted or narrowed behind the
// service's back, and the child must stop working each time.
func TestChildKeyDiesWithItsParent(t *testing.T) {
	ctx := context.Background()
	past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	mutations := map[string]struct {
		sql  string
		args func(parentID string) []any
		want int
	}{
		"parent revoked":  {`UPDATE api_keys SET is_active = 0 WHERE id = ?`, func(p string) []any { return []any{p} }, http.StatusUnauthorized},
		"parent expired":  {`UPDATE api_keys SET expires_at = ? WHERE id = ?`, func(p string) []any { return []any{past, p} }, http.StatusUnauthorized},
		"parent deleted":  {`DELETE FROM api_keys WHERE id = ?`, func(p string) []any { return []any{p} }, http.StatusUnauthorized},
		"parent narrowed": {`UPDATE api_keys SET allowed_cidrs = '["192.0.2.0/24"]' WHERE id = ?`, func(p string) []any { return []any{p} }, http.StatusForbidden},
	}
	for name, m := range mutations {
		database, svc := exchangeFixture(t)
		h := bearerChain(t, database, svc, &captureSink{})
		parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
		child, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if got := bearerStatus(h, child.Key, "203.0.113.5:4000", ""); got != http.StatusNoContent {
			t.Fatalf("%s: live child status %d, want 204", name, got)
		}
		if _, err := database.Exec(m.sql, m.args(parent.ID)...); err != nil {
			t.Fatal(err)
		}
		if got := bearerStatus(h, child.Key, "203.0.113.5:4000", ""); got != m.want {
			t.Errorf("%s: child status %d, want %d", name, got, m.want)
		}
	}
}

// TestClientIPForUsesTheResolverOrThePeerNeverAHeader guards the production wiring: the
// host's trusted-proxy resolver when one is wired, otherwise the socket peer.
func TestClientIPForUsesTheResolverOrThePeerNeverAHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/stacks", nil)
	req.RemoteAddr = "198.51.100.1:4000"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	if got := clientIPFor(&router.AppDeps{})(req); got != "198.51.100.1" {
		t.Fatalf("no resolver: %q, want the peer 198.51.100.1", got)
	}
	app := &router.AppDeps{ResolveClientAddress: func(*http.Request) (string, string, string) {
		return "198.51.100.1", "192.0.2.44", "x-forwarded-for"
	}}
	if got := clientIPFor(app)(req); got != "192.0.2.44" {
		t.Fatalf("with resolver: %q, want 192.0.2.44", got)
	}
}

// TestCorruptAllowListFailsClosed: damage to the stored list refuses the key.
func TestCorruptAllowListFailsClosed(t *testing.T) {
	database, svc := exchangeFixture(t)
	key := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	if _, err := database.Exec(`UPDATE api_keys SET allowed_cidrs = '["not-a-cidr"]' WHERE id = ?`, key.ID); err != nil {
		t.Fatal(err)
	}
	h := bearerChain(t, database, svc, &captureSink{})
	if got := bearerStatus(h, key.Key, "203.0.113.5:4000", ""); got == http.StatusNoContent {
		t.Fatal("a key with a corrupt allow-list was admitted")
	}
}
