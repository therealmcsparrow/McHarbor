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
	errNotFound       = errors.New("secret not found")
	errDenied         = errors.New("access denied")
	errBadCredentials = errors.New("credentials are not a token or an AppRole")
	errNoField        = errors.New("the secret has no such field")
	mountRe           = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)
)

// upstreamError is a Vault answer outside the mapped statuses; only its status is kept.
type upstreamError struct{ status int }

func (e *upstreamError) Error() string { return fmt.Sprintf("vault answered %d", e.status) }

// vaultConfig is a source's non-secret settings, read from the host's config map.
type vaultConfig struct {
	address       string
	namespace     string
	mount         string
	authMethod    string
	appRoleMount  string
	allowLoopback bool
}

// errInsecureHTTP refuses an http:// address the operator did not explicitly allow: the token
// would cross the network in clear.
var errInsecureHTTP = errors.New("an http address needs allow_insecure_http")

func parseConfig(m map[string]string) (vaultConfig, error) {
	cfg := vaultConfig{
		address:       strings.TrimRight(strings.TrimSpace(m["address"]), "/"),
		namespace:     strings.Trim(strings.TrimSpace(m["namespace"]), "/"),
		mount:         strings.Trim(strings.TrimSpace(m["mount"]), "/"),
		authMethod:    strings.TrimSpace(m["auth_method"]),
		appRoleMount:  strings.Trim(strings.TrimSpace(m["approle_mount"]), "/"),
		allowLoopback: m["allow_loopback"] == "true",
	}
	u, err := url.Parse(cfg.address)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return cfg, errors.New("address must be an http(s) URL")
	}
	if u.Scheme == "http" && m["allow_insecure_http"] != "true" {
		return cfg, errInsecureHTTP
	}
	if cfg.mount == "" {
		cfg.mount = "secret"
	}
	if cfg.appRoleMount == "" {
		cfg.appRoleMount = "approle"
	}
	if cfg.authMethod == "" {
		cfg.authMethod = "token"
	}
	if cfg.authMethod != "token" && cfg.authMethod != "approle" {
		return cfg, errors.New("auth_method must be token or approle")
	}
	if !mountRe.MatchString(cfg.mount) || !mountRe.MatchString(cfg.appRoleMount) {
		return cfg, errors.New("mount paths must be plain path segments")
	}
	if cfg.namespace != "" && !mountRe.MatchString(cfg.namespace) {
		return cfg, errors.New("namespace must be plain path segments")
	}
	return cfg, nil
}

// vaultClient speaks Vault's HTTP API directly; Vault and OpenBao share it.
type vaultClient struct {
	http         *http.Client
	httpLoopback *http.Client
}

// newVaultClient dials through the destination guard and refuses redirects, so a token header
// is never replayed to another host and an operator-set address cannot reach cloud metadata.
// The loopback client is used only for a source with allow_loopback.
func newVaultClient() *vaultClient {
	build := func(allowLoopback bool) *http.Client {
		return &http.Client{
			Transport:     guardedTransport(allowLoopback),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &vaultClient{http: build(false), httpLoopback: build(true)}
}

func (c *vaultClient) client(cfg vaultConfig) *http.Client {
	if cfg.allowLoopback {
		return c.httpLoopback
	}
	return c.http
}

// login turns the source's credentials into a client token: the token itself, or an AppRole login.
func (c *vaultClient) login(ctx context.Context, cfg vaultConfig, creds string) (string, error) {
	creds = strings.TrimSpace(creds)
	if cfg.authMethod == "token" {
		if strings.HasPrefix(creds, "{") {
			return "", errBadCredentials
		}
		return creds, nil
	}
	var role struct {
		RoleID   string `json:"role_id"`
		SecretID string `json:"secret_id"`
	}
	if err := json.Unmarshal([]byte(creds), &role); err != nil || role.RoleID == "" || role.SecretID == "" {
		return "", errBadCredentials
	}
	body, err := json.Marshal(map[string]string{"role_id": role.RoleID, "secret_id": role.SecretID})
	if err != nil {
		return "", fmt.Errorf("encoding the approle login: %w", err)
	}
	var out struct {
		Auth struct {
			ClientToken string `json:"client_token"`
		} `json:"auth"`
	}
	if err := c.do(ctx, cfg, http.MethodPost, "/v1/auth/"+cfg.appRoleMount+"/login", "", body, &out); err != nil {
		return "", err
	}
	if out.Auth.ClientToken == "" {
		return "", errDenied
	}
	return out.Auth.ClientToken, nil
}

// read returns the latest version's data map of a KV v2 secret.
func (c *vaultClient) read(ctx context.Context, cfg vaultConfig, token, path string) (map[string]any, error) {
	var out struct {
		Data struct {
			Data map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, "/v1/"+cfg.mount+"/data/"+escapePath(path), token, nil, &out); err != nil {
		return nil, err
	}
	if out.Data.Data == nil {
		return nil, errNotFound
	}
	return out.Data.Data, nil
}

// lookupSelf proves a token is valid without reading any secret.
func (c *vaultClient) lookupSelf(ctx context.Context, cfg vaultConfig, token string) error {
	return c.do(ctx, cfg, http.MethodGet, "/v1/auth/token/lookup-self", token, nil, nil)
}

func (c *vaultClient) do(ctx context.Context, cfg vaultConfig, method, path, token string, body []byte, into any) error {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.address+path, rdr)
	if err != nil {
		return fmt.Errorf("building the vault request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	if cfg.namespace != "" {
		req.Header.Set("X-Vault-Namespace", cfg.namespace)
	}
	resp, err := c.client(cfg).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("calling vault: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("secrets-vault: closing a response body", "error", cerr)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("reading the vault answer: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return errNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errDenied
	case resp.StatusCode >= 300:
		return &upstreamError{status: resp.StatusCode}
	}
	if into == nil {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return &upstreamError{status: resp.StatusCode}
	}
	return nil
}

func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// pick chooses the value a reference names. With a field, that field; without one, the only
// field, or the whole map as JSON when there are several, so a file-shaped secret still resolves.
func pick(data map[string]any, field string) (string, error) {
	if field != "" {
		v, ok := data[field]
		if !ok {
			return "", errNotFound
		}
		return stringify(v)
	}
	if len(data) == 1 {
		for _, v := range data {
			return stringify(v)
		}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", errNoField
	}
	return string(raw), nil
}

func stringify(v any) (string, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", errNoField
	}
	return string(raw), nil
}
