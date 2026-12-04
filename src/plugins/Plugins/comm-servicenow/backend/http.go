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
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	callTimeout     = 30 * time.Second
	maxBodyBytes    = 4 << 20
	maxOperatorText = 300
	defaultRetry    = 30 * time.Second
)

// errRedirect stops the transport from following a redirect, so a misconfigured instance cannot
// bounce the credential-bearing request to another host.
var errRedirect = errors.New("redirect refused")

// errUnauthorized is internal: doJSON turns it into one OAuth refresh and then an operator error.
var errUnauthorized = errors.New("comm-servicenow: unauthorized")

func refuseRedirect(*http.Request, []*http.Request) error { return errRedirect }

// statusError keeps only the HTTP status of a failed call, so a vendor body that echoes a
// credential never reaches a log line through the error chain.
type statusError struct{ Code int }

// Error implements error.
func (e *statusError) Error() string { return "http status " + strconv.Itoa(e.Code) }

var bearerRe = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)

// sanitize makes vendor text safe for an operator: credentials redacted, control characters
// flattened, and the length capped so a stack trace cannot fill the links table.
func sanitize(s string, secrets ...string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "[redacted]")
		}
	}
	s = bearerRe.ReplaceAllString(s, "$1 [redacted]")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxOperatorText {
		s = string(r[:maxOperatorText]) + "…"
	}
	return s
}

// doJSON is the one HTTP path every Table API and Event Management call takes. A 401 on OAuth
// drops the cached token and retries once, which covers a token revoked or expired mid-run.
func (c *Client) doJSON(ctx context.Context, cfg snConfig, method, path string, body, out any) error {
	err := c.doOnce(ctx, cfg, method, path, body, out)
	if errors.Is(err, errUnauthorized) && cfg.AuthType == authOAuth {
		tokens.drop(cfg)
		err = c.doOnce(ctx, cfg, method, path, body, out)
	}
	if errors.Is(err, errUnauthorized) {
		return fmt.Errorf("%w: %w: ServiceNow rejected the credentials (401); check the integration user or the OAuth client", incident.ErrOperatorMessage, &statusError{Code: http.StatusUnauthorized})
	}
	return err
}

func (c *Client) doOnce(ctx context.Context, cfg snConfig, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var rdr io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.BaseURL+path, rdr)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err := c.authorize(ctx, cfg, req); err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return transportError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %w", incident.ErrRetryable, err)
	}
	if err := c.classify(resp, raw, cfg); err != nil {
		return err
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// transportError separates the failures an operator must fix (a redirect, a refused address) from
// the network ones the outbox should retry.
func transportError(err error) error {
	switch {
	case errors.Is(err, errRedirect):
		return operatorf("ServiceNow answered with a redirect; set instance_url to the final https:// address")
	case errors.Is(err, errDestinationRefused):
		return fmt.Errorf("%w: %w", incident.ErrOperatorMessage, errDestinationRefused)
	}
	return fmt.Errorf("%w: transport: %w", incident.ErrRetryable, err)
}

// classify maps a ServiceNow status to the outbox's vocabulary: retry, orphan, or park with a
// message the operator can act on.
func (c *Client) classify(resp *http.Response, raw []byte, cfg snConfig) error {
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusUnauthorized:
		return errUnauthorized
	case code == http.StatusTooManyRequests || (code >= 500 && resp.Header.Get("Retry-After") != ""):
		return &incident.RetryAfterError{After: retryAfter(resp.Header.Get("Retry-After"), c.now())}
	case code >= 500:
		return fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: code})
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", incident.ErrNotFound, &statusError{Code: code})
	case code == http.StatusForbidden:
		return fmt.Errorf("%w: %w: ServiceNow denied the operation (403); the integration user is missing a role or an ACL (itil, or evt_mgmt_integration for event mode)", incident.ErrOperatorMessage, &statusError{Code: code})
	}
	text := vendorText(raw, cfg.secrets()...)
	if text == "" {
		text = "ServiceNow rejected the request"
	}
	return fmt.Errorf("%w: %w: %s (%d)", incident.ErrOperatorMessage, &statusError{Code: code}, text, code)
}

// vendorText turns the {error:{message,detail}} envelope into one operator line.
func vendorText(raw []byte, secrets ...string) string {
	var env struct {
		Error struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return ""
	}
	return sanitize(env.Error.Message+" "+env.Error.Detail, secrets...)
}

func (c snConfig) secrets() []string {
	return []string{c.Password, c.ClientSecret, c.WebhookSecret}
}

func retryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return defaultRetry
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return defaultRetry
}

func isStatus(err error, code int) bool {
	var se *statusError
	return errors.As(err, &se) && se.Code == code
}
