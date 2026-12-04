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

// errRedirect stops the transport from following a redirect, so a misconfigured account cannot
// bounce the key-bearing request to another host.
var errRedirect = errors.New("redirect refused")

// statusError keeps only the HTTP status of a failed call, so a vendor body that echoes a
// credential never reaches a log line through the error chain.
type statusError struct{ Code int }

// Error implements error.
func (e *statusError) Error() string { return "http status " + strconv.Itoa(e.Code) }

// do is the one HTTP path every Freshservice call takes.
func (c *Client) do(ctx context.Context, cfg fsConfig, method, path string, body, out any) error {
	return c.doRate(ctx, cfg, method, path, body, out, nil)
}

// doRate is do plus the remaining account rate budget, read from X-RateLimit-Remaining (-1 when
// the header is absent); only Poll asks for it.
func (c *Client) doRate(ctx context.Context, cfg fsConfig, method, path string, body, out any, remaining *int) error {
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
	req.SetBasicAuth(cfg.APIKey, "X")
	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, errRedirect) {
			return operatorf("Freshservice answered with a redirect; set the helpdesk URL to the final https:// address")
		}
		return fmt.Errorf("%w: transport: %w", incident.ErrRetryable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if remaining != nil {
		*remaining = -1
		if n, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining"))); err == nil {
			*remaining = n
		}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %w", incident.ErrRetryable, err)
	}
	if err := c.classify(resp, raw, cfg); err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// classify maps a Freshservice status to the outbox's vocabulary: retry, orphan, or park with a
// message the operator can act on.
func (c *Client) classify(resp *http.Response, raw []byte, cfg fsConfig) error {
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusTooManyRequests || code >= 500:
		if code == http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "" {
			return &incident.RetryAfterError{After: retryAfter(resp.Header.Get("Retry-After"), c.now())}
		}
		return fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: code})
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", incident.ErrNotFound, &statusError{Code: code})
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Errorf("%w: %w: Freshservice rejected the API key (%d); check the key and that the agent's role can create and edit tickets", incident.ErrOperatorMessage, &statusError{Code: code}, code)
	case code == http.StatusBadRequest || code == http.StatusUnprocessableEntity || code == http.StatusConflict:
		text := fsErrorText(raw, cfg.APIKey, cfg.WebhookSecret)
		if text == "" {
			text = "Freshservice rejected the request"
		}
		return fmt.Errorf("%w: %w: %s", incident.ErrOperatorMessage, &statusError{Code: code}, text)
	}
	return &statusError{Code: code}
}

// fsErrorText turns the {description, errors[{field,message}]} envelope into one operator line
// that names every rejected field.
func fsErrorText(data []byte, secrets ...string) string {
	var env struct {
		Description string `json:"description"`
		Message     string `json:"message"`
		Errors      []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(data, &env) != nil {
		return ""
	}
	parts := []string{}
	for _, e := range env.Errors {
		parts = append(parts, e.Field+": "+e.Message)
	}
	if len(parts) == 0 {
		parts = append(parts, env.Description+" "+env.Message)
	}
	return sanitize(strings.Join(parts, "; "), secrets...)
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

// sanitize makes vendor text safe for an operator: credentials redacted, control characters
// flattened, and the length capped so a stack trace cannot fill the tickets table.
func sanitize(s string, secrets ...string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "[redacted]")
		}
	}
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
