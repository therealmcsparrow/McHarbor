// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const tokenTTL = 20 * time.Minute

type cachedToken struct {
	value   string
	expires time.Time
}

// tokenCache is the plugin's only state. It holds session tokens in memory, keyed by a hash of
// the tenant and user, and never a password.
type tokenCache struct {
	mu      sync.Mutex
	loginMu sync.Mutex
	m       map[string]cachedToken
}

func cacheKey(cfg smConfig) string {
	return hashKey(cfg.BaseURL+"|"+cfg.TenantID+"|"+cfg.Username, 32)
}

func (c *Client) cached(key string) (string, bool) {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()
	t, ok := c.tokens.m[key]
	if ok && c.now().Before(t.expires) {
		return t.value, true
	}
	delete(c.tokens.m, key)
	return "", false
}

// token returns a live session token, logging in at most once at a time so four concurrent poll
// workers share one login instead of costing the identity service four.
func (c *Client) token(ctx context.Context, cfg smConfig) (string, error) {
	key := cacheKey(cfg)
	if v, ok := c.cached(key); ok {
		return v, nil
	}
	c.tokens.loginMu.Lock()
	defer c.tokens.loginMu.Unlock()
	if v, ok := c.cached(key); ok {
		return v, nil
	}
	loginURL := cfg.BaseURL + "/auth/authentication-endpoint/authenticate/token?TENANTID=" + url.QueryEscape(cfg.TenantID)
	var tok string
	err := c.doJSON(ctx, cfg, http.MethodPost, loginURL, map[string]string{"login": cfg.Username, "password": cfg.Password}, &tok, nil)
	if errors.Is(err, errUnauthorized) || errors.Is(err, errForbidden) {
		return "", operatorf("login refused for the integration user; check the username, password and tenant ID")
	}
	if err != nil {
		return "", fmt.Errorf("comm-opentext-sm: login: %w", err)
	}
	tok = strings.Trim(tok, `"`)
	if tok == "" || len(tok) > 4096 || strings.ContainsAny(tok, " <>\r\n\t;,\"") {
		return "", operatorf("login returned no usable token")
	}
	c.tokens.mu.Lock()
	c.tokens.m[key] = cachedToken{value: tok, expires: c.now().Add(tokenTTL)}
	c.tokens.mu.Unlock()
	return tok, nil
}

func (c *Client) forget(cfg smConfig) {
	c.tokens.mu.Lock()
	delete(c.tokens.m, cacheKey(cfg))
	c.tokens.mu.Unlock()
}

func cookieAuth(tok string) func(*http.Request) {
	return func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "SMAX_AUTH_TOKEN", Value: tok})
		r.AddCookie(&http.Cookie{Name: "LWSSO_COOKIE_KEY", Value: tok})
	}
}
