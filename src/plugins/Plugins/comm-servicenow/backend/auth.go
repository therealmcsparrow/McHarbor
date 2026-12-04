// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	tokenRefreshMargin = 60 * time.Second
	defaultTokenTTL    = 1800 * time.Second
)

type tokenEntry struct {
	token   string
	expires time.Time
}

// tokenCache keeps OAuth tokens in plugin-process memory only, keyed by instance and client, so a
// restart or Shutdown forgets every one of them.
type tokenCache struct {
	mu sync.Mutex
	m  map[string]tokenEntry
}

var tokens = &tokenCache{m: map[string]tokenEntry{}}

func tokenKey(cfg snConfig) string { return cfg.BaseURL + "|" + cfg.ClientID }

func (tc *tokenCache) reset() {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	tc.m = map[string]tokenEntry{}
}

func (tc *tokenCache) drop(cfg snConfig) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	delete(tc.m, tokenKey(cfg))
}

func (tc *tokenCache) get(key string) (string, bool) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	e, ok := tc.m[key]
	return e.token, ok && time.Until(e.expires) > tokenRefreshMargin
}

func (tc *tokenCache) put(key, token string, ttl time.Duration) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	tc.m[key] = tokenEntry{token: token, expires: time.Now().Add(ttl)}
}

func (c *Client) authorize(ctx context.Context, cfg snConfig, req *http.Request) error {
	if cfg.AuthType == authBasic {
		req.SetBasicAuth(cfg.Username, cfg.Password)
		return nil
	}
	tok, err := c.token(ctx, cfg)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	return nil
}

// token returns the cached client-credentials token or mints one. Two callers racing may both
// mint; the cost is one extra request and the later token simply replaces the earlier.
func (c *Client) token(ctx context.Context, cfg snConfig) (string, error) {
	key := tokenKey(cfg)
	if tok, ok := tokens.get(key); ok {
		return tok, nil
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {cfg.ClientID}, "client_secret": {cfg.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/oauth_token.do", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", transportError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("%w: read token response: %w", incident.ErrRetryable, err)
	}
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		return "", fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: resp.StatusCode})
	}
	if resp.StatusCode != http.StatusOK {
		return "", operatorf("ServiceNow refused the OAuth token request (%d); check the client credentials and that glide.oauth.inbound.client.credential.grant_type.enabled is true", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.AccessToken == "" {
		return "", operatorf("the ServiceNow OAuth response carried no access_token")
	}
	ttl := time.Duration(out.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	tokens.put(key, out.AccessToken, ttl)
	return out.AccessToken, nil
}
