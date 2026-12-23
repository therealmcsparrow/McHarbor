// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const maxResponse = 1 << 20

var (
	errNotFound = errors.New("secret not found")
	errDenied   = errors.New("access denied")
	slugRe      = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
)

// upstreamError is an Infisical answer outside the mapped statuses; only its status is kept.
type upstreamError struct{ status int }

func (e *upstreamError) Error() string { return fmt.Sprintf("infisical answered %d", e.status) }

// machineIdentity is a machine identity's universal-auth login.
type machineIdentity struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// infisicalConfig is a source's non-secret settings.
type infisicalConfig struct {
	siteURL       string
	projectID     string
	environment   string
	secretPath    string
	allowLoopback bool
}

// errInsecureHTTP refuses an http:// site the operator did not explicitly allow: the client
// secret would cross the network in clear.
var errInsecureHTTP = errors.New("an http site needs allow_insecure_http")

func parseConfig(m map[string]string) (infisicalConfig, error) {
	cfg := infisicalConfig{
		siteURL:       strings.TrimRight(strings.TrimSpace(m["site_url"]), "/"),
		projectID:     strings.TrimSpace(m["project_id"]),
		environment:   strings.TrimSpace(m["environment"]),
		secretPath:    strings.TrimSpace(m["secret_path"]),
		allowLoopback: m["allow_loopback"] == "true",
	}
	if cfg.siteURL == "" {
		cfg.siteURL = "https://app.infisical.com"
	}
	u, err := url.Parse(cfg.siteURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return cfg, errors.New("site_url must be an http(s) URL")
	}
	if u.Scheme == "http" && m["allow_insecure_http"] != "true" {
		return cfg, errInsecureHTTP
	}
	if !slugRe.MatchString(cfg.projectID) || !slugRe.MatchString(cfg.environment) {
		return cfg, errors.New("project_id and environment are required")
	}
	if cfg.secretPath == "" {
		cfg.secretPath = "/"
	}
	if !strings.HasPrefix(cfg.secretPath, "/") || strings.Contains(cfg.secretPath, "..") {
		return cfg, errors.New("secret_path must start with /")
	}
	return cfg, nil
}

// infisicalClient calls Infisical's REST API directly; it refuses redirects so a bearer token
// is never replayed to another host.
type infisicalClient struct {
	http         *http.Client
	httpLoopback *http.Client
}

// newInfisicalClient builds a strict client and one for sources with allow_loopback.
func newInfisicalClient() *infisicalClient {
	build := func(allowLoopback bool) *http.Client {
		return &http.Client{
			Transport:     guardedTransport(allowLoopback),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &infisicalClient{http: build(false), httpLoopback: build(true)}
}

func (c *infisicalClient) client(cfg infisicalConfig) *http.Client {
	if cfg.allowLoopback {
		return c.httpLoopback
	}
	return c.http
}

// login exchanges the machine identity for a short-lived access token.
func (c *infisicalClient) login(ctx context.Context, cfg infisicalConfig, id machineIdentity) (string, error) {
	body, err := json.Marshal(map[string]string{"clientId": id.ClientID, "clientSecret": id.ClientSecret})
	if err != nil {
		return "", fmt.Errorf("encoding the login: %w", err)
	}
	var out struct {
		AccessToken string `json:"accessToken"`
	}
	if err := c.do(ctx, cfg, cfg.siteURL+"/api/v1/auth/universal-auth/login", http.MethodPost, "", body, &out); err != nil {
		if errors.Is(err, errNotFound) {
			return "", errDenied
		}
		return "", err
	}
	if out.AccessToken == "" {
		return "", errDenied
	}
	return out.AccessToken, nil
}

// secret reads one secret's value from a folder of the configured project and environment.
func (c *infisicalClient) secret(ctx context.Context, cfg infisicalConfig, token, folder, name string) (string, error) {
	q := url.Values{"workspaceId": {cfg.projectID}, "environment": {cfg.environment}, "secretPath": {folder}}
	var out struct {
		Secret struct {
			SecretValue *string `json:"secretValue"`
		} `json:"secret"`
	}
	if err := c.do(ctx, cfg, cfg.siteURL+"/api/v3/secrets/raw/"+url.PathEscape(name)+"?"+q.Encode(), http.MethodGet, token, nil, &out); err != nil {
		return "", err
	}
	if out.Secret.SecretValue == nil {
		return "", errNotFound
	}
	return *out.Secret.SecretValue, nil
}

func (c *infisicalClient) do(ctx context.Context, cfg infisicalConfig, target, method, token string, body []byte, into any) error {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rdr)
	if err != nil {
		return fmt.Errorf("building the infisical request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.client(cfg).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("calling infisical: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("secrets-infisical: closing a response body", "error", cerr)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("reading the infisical answer: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return errNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errDenied
	case resp.StatusCode >= 300:
		return &upstreamError{status: resp.StatusCode}
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return &upstreamError{status: resp.StatusCode}
	}
	return nil
}
