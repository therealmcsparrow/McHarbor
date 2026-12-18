// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/base64"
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
	errNotFound   = errors.New("secret not found")
	errDenied     = errors.New("access denied")
	errBadToken   = errors.New("not a Secrets Manager access token")
	secretIDRe    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	regionDefault = map[string][2]string{
		"us": {"https://api.bitwarden.com", "https://identity.bitwarden.com"},
		"eu": {"https://api.bitwarden.eu", "https://identity.bitwarden.eu"},
	}
)

// upstreamError is a Bitwarden answer outside the mapped statuses; only its status is kept.
type upstreamError struct{ status int }

func (e *upstreamError) Error() string { return fmt.Sprintf("bitwarden answered %d", e.status) }

// accessToken is a parsed "0.<client id>.<client secret>:<base64 key>" machine-account token.
type accessToken struct {
	clientID     string
	clientSecret string
	key          []byte
}

func parseAccessToken(s string) (accessToken, error) {
	left, keyB64, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return accessToken{}, errBadToken
	}
	parts := strings.Split(left, ".")
	if len(parts) != 3 || parts[0] != "0" || parts[1] == "" || parts[2] == "" {
		return accessToken{}, errBadToken
	}
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil || len(key) != 16 {
		return accessToken{}, errBadToken
	}
	return accessToken{clientID: parts[1], clientSecret: parts[2], key: key}, nil
}

// bwConfig is a source's non-secret settings: which Bitwarden cloud, or a self-hosted server.
type bwConfig struct {
	apiURL        string
	identityURL   string
	allowLoopback bool
}

// errInsecureHTTP refuses an http:// server the operator did not explicitly allow: the access
// token would cross the network in clear.
var errInsecureHTTP = errors.New("an http server needs allow_insecure_http")

func parseConfig(m map[string]string) (bwConfig, error) {
	region := strings.TrimSpace(m["region"])
	if region == "" {
		region = "us"
	}
	var cfg bwConfig
	if d, ok := regionDefault[region]; ok {
		cfg = bwConfig{apiURL: d[0], identityURL: d[1]}
	} else if region != "custom" {
		return cfg, errors.New("region must be us, eu or custom")
	}
	if v := strings.TrimRight(strings.TrimSpace(m["api_url"]), "/"); v != "" {
		cfg.apiURL = v
	}
	if v := strings.TrimRight(strings.TrimSpace(m["identity_url"]), "/"); v != "" {
		cfg.identityURL = v
	}
	for _, raw := range []string{cfg.apiURL, cfg.identityURL} {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" {
			return cfg, errors.New("api_url and identity_url must be http(s) URLs")
		}
		if u.Scheme == "http" && m["allow_insecure_http"] != "true" {
			return cfg, errInsecureHTTP
		}
	}
	cfg.allowLoopback = m["allow_loopback"] == "true"
	return cfg, nil
}

// session is a signed-in machine account: its bearer token and the organization key that
// opens every secret it can read.
type session struct {
	bearer string
	orgKey symmetricKey
}

// bwClient calls Bitwarden's identity and API servers directly and refuses redirects.
type bwClient struct {
	http         *http.Client
	httpLoopback *http.Client
}

// newBWClient builds a strict client and one for sources with allow_loopback.
func newBWClient() *bwClient {
	build := func(allowLoopback bool) *http.Client {
		return &http.Client{
			Transport:     guardedTransport(allowLoopback),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &bwClient{http: build(false), httpLoopback: build(true)}
}

func (c *bwClient) client(cfg bwConfig) *http.Client {
	if cfg.allowLoopback {
		return c.httpLoopback
	}
	return c.http
}

// login exchanges the access token for a bearer token and opens the organization key it carries.
func (c *bwClient) login(ctx context.Context, cfg bwConfig, tok accessToken) (session, error) {
	form := url.Values{
		"scope":         {"api.secrets"},
		"grant_type":    {"client_credentials"},
		"client_id":     {tok.clientID},
		"client_secret": {tok.clientSecret},
	}
	var out struct {
		AccessToken      string `json:"access_token"`
		EncryptedPayload string `json:"encrypted_payload"`
	}
	err := c.do(ctx, cfg, http.MethodPost, cfg.identityURL+"/connect/token", "", "application/x-www-form-urlencoded",
		strings.NewReader(form.Encode()), &out)
	if errors.Is(err, errNotFound) || isBadRequest(err) {
		return session{}, errDenied
	}
	if err != nil {
		return session{}, err
	}
	if out.AccessToken == "" || out.EncryptedPayload == "" {
		return session{}, errDenied
	}
	tokenKey, err := accessTokenKey(tok.key)
	if err != nil {
		return session{}, err
	}
	payload, err := decryptEncString(out.EncryptedPayload, tokenKey)
	if err != nil {
		return session{}, errDenied
	}
	var p struct {
		EncryptionKey string `json:"encryptionKey"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return session{}, errCrypto
	}
	raw, err := base64.StdEncoding.DecodeString(p.EncryptionKey)
	if err != nil {
		return session{}, errCrypto
	}
	orgKey, err := keyFrom64(raw)
	if err != nil {
		return session{}, err
	}
	return session{bearer: out.AccessToken, orgKey: orgKey}, nil
}

// secret reads and decrypts one field ("value", "key" or "note") of a secret by its id.
func (c *bwClient) secret(ctx context.Context, cfg bwConfig, s session, id, field string) (string, error) {
	var out map[string]any
	if err := c.do(ctx, cfg, http.MethodGet, cfg.apiURL+"/secrets/"+url.PathEscape(id), s.bearer, "", nil, &out); err != nil {
		return "", err
	}
	enc, _ := out[field].(string)
	if enc == "" {
		return "", errNotFound
	}
	plain, err := decryptEncString(enc, s.orgKey)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func isBadRequest(err error) bool {
	var ue *upstreamError
	return errors.As(err, &ue) && ue.status == http.StatusBadRequest
}

func (c *bwClient) do(ctx context.Context, cfg bwConfig, method, target, bearer, contentType string, body io.Reader, into any) error {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return fmt.Errorf("building the bitwarden request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.client(cfg).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("calling bitwarden: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("secrets-bitwarden: closing a response body", "error", cerr)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("reading the bitwarden answer: %w", err)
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
