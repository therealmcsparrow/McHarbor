// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/base64"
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

// errRedirect stops the transport from following a redirect, so a misconfigured URL cannot
// bounce the credential-bearing request to another host.
var errRedirect = errors.New("redirect refused")

// statusError keeps only the HTTP status of a failed call, so a vendor body that echoes a
// credential never reaches a log line through the error chain.
type statusError struct{ Code int }

// Error implements error.
func (e *statusError) Error() string { return "http status " + strconv.Itoa(e.Code) }

// credentialText matches an Authorization-style fragment (scheme word plus value) that a
// vendor error body might echo back.
var credentialText = regexp.MustCompile(`(?i)\b(?:authorization|bearer|basic)\b(?:[:\s]+(?:basic|bearer)\b)?[:\s]+[A-Za-z0-9+/=._~-]+`)

// do is the one HTTP path every TOPdesk call takes: Basic auth with the API account and its
// application token, a 30 second ceiling, and a status mapped to the outbox's vocabulary. It
// returns the HTTP status because 204 (no match) and 206 (more pages) both carry meaning.
func (c *Client) do(ctx context.Context, cfg tdConfig, method, path string, body, out any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var rdr io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("encode request: %w", err)
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.api(path), rdr)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.SetBasicAuth(cfg.Login, cfg.Token)
	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, errRedirect) {
			return 0, operatorf("TOPdesk answered with a redirect; set the TOPdesk URL to the final https:// address")
		}
		return 0, fmt.Errorf("%w: transport: %w", incident.ErrRetryable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("%w: read response: %w", incident.ErrRetryable, err)
	}
	if err := c.classify(resp, raw, cfg); err != nil {
		return resp.StatusCode, err
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

// classify maps a TOPdesk status to the outbox's vocabulary: retry, orphan, or park with a
// message the operator can act on.
func (c *Client) classify(resp *http.Response, raw []byte, cfg tdConfig) error {
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusTooManyRequests || code == http.StatusServiceUnavailable:
		if after, ok := retryAfter(resp.Header.Get("Retry-After"), c.now()); ok || code == http.StatusTooManyRequests {
			return &incident.RetryAfterError{After: after}
		}
		return fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: code})
	case code >= 500:
		return fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: code})
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", incident.ErrNotFound, &statusError{Code: code})
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Errorf("%w: %w: TOPdesk rejected the API account (%d); check the login name, the application token and that the account's permission group allows REST API read and incident edit", incident.ErrOperatorMessage, &statusError{Code: code}, code)
	}
	text := vendorMessage(raw, cfg.Token, cfg.WebhookSecret, basicValue(cfg))
	if text == "" {
		text = "TOPdesk rejected the request"
	}
	return fmt.Errorf("%w: %w: %s", incident.ErrOperatorMessage, &statusError{Code: code}, text)
}

func basicValue(cfg tdConfig) string {
	return base64.StdEncoding.EncodeToString([]byte(cfg.Login + ":" + cfg.Token))
}

// vendorMessage reads TOPdesk's {message} or [{message}] error body; the shape is observed in
// integrations rather than specified, so anything else degrades to an empty detail and raw
// bytes are never echoed.
func vendorMessage(raw []byte, secrets ...string) string {
	type msg struct {
		Message string `json:"message"`
	}
	var list []msg
	var one msg
	text := ""
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		parts := make([]string, 0, len(list))
		for _, m := range list {
			parts = append(parts, m.Message)
		}
		text = strings.Join(parts, "; ")
	} else if json.Unmarshal(raw, &one) == nil {
		text = one.Message
	}
	return sanitize(text, secrets...)
}

func retryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return defaultRetry, false
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now), true
	}
	return defaultRetry, false
}

// sanitize makes vendor text safe for an operator: credentials redacted, control characters
// flattened, and the length capped so a stack trace cannot fill the tickets table.
func sanitize(s string, secrets ...string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "[redacted]")
		}
	}
	s = credentialText.ReplaceAllString(s, "[redacted]")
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
