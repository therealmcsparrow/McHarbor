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
	"sort"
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

// errRedirect stops the transport from following a redirect, so a misconfigured site cannot
// bounce the credential-bearing request to another host.
var errRedirect = errors.New("redirect refused")

func refuseRedirect(*http.Request, []*http.Request) error { return errRedirect }

// statusError keeps only the HTTP status of a failed call, so a vendor body that echoes a
// credential never reaches a log line through the error chain.
type statusError struct{ Code int }

// Error implements error.
func (e *statusError) Error() string { return "http status " + strconv.Itoa(e.Code) }

// Client is the stateless Jira Service Management adapter; opsBase is overridable so tests can
// stand in for api.atlassian.com.
type Client struct {
	hc      *http.Client
	opsBase string
	now     func() time.Time
}

// NewClient returns a Client whose Ops calls go to api.atlassian.com unless a test overrides it;
// a nil hc gets the guarded transport and a redirect refusal.
func NewClient(hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: callTimeout + 5*time.Second, Transport: guardedTransport(), CheckRedirect: refuseRedirect}
	}
	return &Client{hc: hc, opsBase: "https://api.atlassian.com", now: time.Now}
}

func (c *Client) authorize(cfg jsmConfig, req *http.Request) {
	if cfg.Deployment == "cloud" {
		req.SetBasicAuth(cfg.Email, cfg.Token)
		return
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
}

var credentialRe = regexp.MustCompile(`(?i)(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)

// sanitize makes vendor text safe for an operator: credentials redacted, control characters
// flattened, and the length capped so a stack trace cannot fill the tickets table.
func sanitize(s string, secrets ...string) string {
	for _, sec := range secrets {
		if len(sec) >= 4 {
			s = strings.ReplaceAll(s, sec, "[redacted]")
		}
	}
	s = credentialRe.ReplaceAllString(s, "$1 [redacted]")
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

func jiraErrorText(data []byte) string {
	var env struct {
		ErrorMessages []string          `json:"errorMessages"`
		Errors        map[string]string `json:"errors"`
		ErrorMessage  string            `json:"errorMessage"`
		Message       string            `json:"message"`
	}
	if json.Unmarshal(data, &env) != nil {
		return ""
	}
	parts := append([]string{}, env.ErrorMessages...)
	for field, msg := range env.Errors {
		parts = append(parts, field+": "+msg)
	}
	sort.Strings(parts)
	for _, s := range []string{env.ErrorMessage, env.Message} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "; ")
}

// do is the one HTTP path every call takes. It takes an absolute URL because two hosts are
// involved (the site and api.atlassian.com), bounds time and body size, and classifies the
// status for the host's outbox.
func (c *Client) do(ctx context.Context, cfg jsmConfig, method, absURL string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var rdr io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("comm-jira-service-management: encode body: %w", err)
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, absURL, rdr)
	if err != nil {
		return fmt.Errorf("comm-jira-service-management: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.authorize(cfg, req)
	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, errRedirect) {
			return fmt.Errorf("%w: Jira answered with a redirect; set the Site URL to the final https:// address", incident.ErrOperatorMessage)
		}
		return fmt.Errorf("%w: transport: %w", incident.ErrRetryable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // a failed close of a fully read response body is not actionable
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %w", incident.ErrRetryable, err)
	}
	if err := c.classify(resp, raw, cfg); err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("comm-jira-service-management: decode response: %w", err)
		}
	}
	return nil
}

// classify maps a status to the outbox's vocabulary: retry, orphan, or park with a message the
// operator can act on. Jira Cloud answers 401, not 403, for an expired API token.
func (c *Client) classify(resp *http.Response, raw []byte, cfg jsmConfig) error {
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusTooManyRequests || (code >= 500 && resp.Header.Get("Retry-After") != ""):
		return &incident.RetryAfterError{After: retryAfter(resp.Header.Get("Retry-After"), c.now())}
	case code >= 500:
		return fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: code})
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", incident.ErrNotFound, &statusError{Code: code})
	case code == http.StatusUnauthorized:
		return fmt.Errorf("%w: %w: Jira rejected the credentials (401); check the email and API token or PAT", incident.ErrOperatorMessage, &statusError{Code: code})
	case code == http.StatusForbidden:
		return fmt.Errorf("%w: %w: the account lacks permission for this action (403)", incident.ErrOperatorMessage, &statusError{Code: code})
	}
	text := sanitize(jiraErrorText(raw), cfg.secrets()...)
	if text == "" {
		text = "no detail"
	}
	return fmt.Errorf("%w: %w: Jira rejected the request (%d): %s", incident.ErrOperatorMessage, &statusError{Code: code}, code, text)
}

func retryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return defaultRetry
	}
	if s, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return defaultRetry
}
