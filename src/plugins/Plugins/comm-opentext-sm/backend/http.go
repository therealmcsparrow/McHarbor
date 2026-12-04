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

var (
	// errRedirect stops the transport from following a redirect, so a misconfigured tenant cannot
	// bounce a credential-bearing request to another host.
	errRedirect     = errors.New("redirect refused")
	errUnauthorized = errors.New("comm-opentext-sm: session rejected")
	errForbidden    = errors.New("comm-opentext-sm: forbidden")
)

// statusError keeps only the HTTP status of a failed call, so a vendor body that echoes a
// credential never reaches a log line through the error chain.
type statusError struct{ Code int }

// Error implements error.
func (e *statusError) Error() string { return "http status " + strconv.Itoa(e.Code) }

// doJSON is the one HTTP path every OpenText call takes. A 2xx text/html answer is the SSO login
// page and maps to errUnauthorized, so HTML is never decoded as JSON; a *string out receives the
// trimmed raw body (the login token).
func (c *Client) doJSON(ctx context.Context, cfg smConfig, method, url string, body, out any, auth func(*http.Request)) error {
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
	req, err := http.NewRequestWithContext(ctx, method, url, rdr)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != nil {
		auth(req)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, errRedirect) {
			return operatorf("OpenText Service Management answered with a redirect; set the instance URL to the final https:// host")
		}
		return fmt.Errorf("%w: transport: %w", incident.ErrRetryable, redactTransport(err))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %w", incident.ErrRetryable, err)
	}
	if err := c.classify(resp, raw, cfg); err != nil {
		return err
	}
	if s, ok := out.(*string); ok {
		*s = strings.TrimSpace(string(raw))
		return nil
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		return errUnauthorized
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// redactTransport drops the request URL a *url.Error carries, because it holds the tenant query.
func redactTransport(err error) error {
	var ue interface{ Unwrap() error }
	if errors.As(err, &ue) {
		return ue.Unwrap()
	}
	return err
}

// classify maps an OpenText status to the outbox's vocabulary: retry, orphan, re-login, or park
// with a message the operator can act on.
func (c *Client) classify(resp *http.Response, raw []byte, cfg smConfig) error {
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusTooManyRequests:
		return &incident.RetryAfterError{After: retryAfter(resp.Header.Get("Retry-After"), c.now())}
	case code >= 500:
		return fmt.Errorf("%w: %w", incident.ErrRetryable, &statusError{Code: code})
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", incident.ErrNotFound, &statusError{Code: code})
	case code == http.StatusUnauthorized:
		return errUnauthorized
	case code == http.StatusForbidden:
		return errForbidden
	}
	return fmt.Errorf("%w: %w: OpenText Service Management rejected the request (%d): %s", incident.ErrOperatorMessage, &statusError{Code: code}, code, vendorText(raw, cfg.secrets()...))
}

func retryAfter(v string, now time.Time) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return defaultRetry
}

// vendorText returns only the message strings of an error body, never the raw body, which on the
// login endpoint can echo the submitted login.
func vendorText(raw []byte, secrets ...string) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "response was not JSON"
	}
	var msgs []string
	var walk func(any)
	walk = func(n any) {
		switch t := n.(type) {
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if s, ok := t[k].(string); ok && (strings.EqualFold(k, "message") || strings.EqualFold(k, "errorMessage")) {
					msgs = append(msgs, s)
					continue
				}
				walk(t[k])
			}
		case []any:
			for _, val := range t {
				walk(val)
			}
		}
	}
	walk(v)
	out := sanitize(strings.Join(msgs, "; "), secrets...)
	if out == "" {
		return "no reason given"
	}
	return out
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
