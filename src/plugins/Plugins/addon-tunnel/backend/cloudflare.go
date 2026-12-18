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
	"net/url"
	"strings"
	"time"
)

// cloudflareBase is the Cloudflare API root. The API token is only ever sent to this host.
const cloudflareBase = "https://api.cloudflare.com/client/v4"

// catchAllService is the rule Cloudflare requires last in a tunnel's ingress list.
const catchAllService = "http_status:404"

// dnsMarkerPrefix starts the comment of every DNS record this plugin creates. A record is deleted
// only when its comment carries the exact marker of the exposure that made it.
const dnsMarkerPrefix = "mcharbor-tunnel:"

// cfScope names the Cloudflare objects one tunnel operates on.
type cfScope struct{ Account, Tunnel, Zone string }

// cloudflareAPI is the slice of the Cloudflare API the service uses; tests substitute a fake.
type cloudflareAPI interface {
	// Check proves the token can read the tunnel's configuration.
	Check(ctx context.Context, s cfScope) error
	// Expose routes host to service through the tunnel and creates a marked CNAME for it, returning the
	// record id. It refuses a hostname that already has an ingress rule or any DNS record, and changes
	// nothing in that case.
	Expose(ctx context.Context, s cfScope, host, service, marker string) (recordID string, err error)
	// SetService switches the rule that routes host from service "from" to "to", leaving the hostname and its
	// DNS record in place. A rule that is not exactly host -> from is not ours any more and is not touched.
	SetService(ctx context.Context, s cfScope, host, from, to string) error
	// Unexpose removes the ingress rule that routes host to service, and the DNS record recordID only when
	// it still carries marker and points at this tunnel. Anything else is left exactly as it is.
	Unexpose(ctx context.Context, s cfScope, host, service, recordID, marker string) error
}

// cfError is a refusal from the Cloudflare API. It never carries the request, so the token cannot leak.
type cfError struct {
	Status  int
	Code    int
	Message string
}

func (e *cfError) Error() string {
	return fmt.Sprintf("cloudflare api status %d code %d: %s", e.Status, e.Code, e.Message)
}

// cfClient implements cloudflareAPI over HTTP.
type cfClient struct {
	base  string
	token string
	hc    *http.Client
}

// newCloudflare returns a client for the real API.
func newCloudflare(token string) cloudflareAPI {
	return &cfClient{base: cloudflareBase, token: token, hc: &http.Client{Timeout: 30 * time.Second}}
}

type cfEnvelope struct {
	Success bool            `json:"success"`
	Errors  []cfErrorDetail `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

type cfErrorDetail struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c *cfClient) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding cloudflare request: %w", err)
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return fmt.Errorf("building cloudflare request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("calling cloudflare: %w", scrub(err))
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("reading cloudflare response: %w", err)
	}
	var env cfEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return &cfError{Status: res.StatusCode, Message: "unreadable response"}
	}
	if res.StatusCode >= 300 || !env.Success {
		e := &cfError{Status: res.StatusCode, Message: "request failed"}
		if len(env.Errors) > 0 {
			e.Code, e.Message = env.Errors[0].Code, env.Errors[0].Message
		}
		return e
	}
	if out != nil {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("decoding cloudflare result: %w", err)
		}
	}
	return nil
}

// scrub drops the URL from a transport error; the client never puts the token in a URL, but the
// wrapped *url.Error would still echo the full request address.
func scrub(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// ingressRule is one tunnel ingress entry. Fields this plugin does not own survive a round trip.
type ingressRule struct {
	Hostname      string          `json:"hostname,omitempty"`
	Path          string          `json:"path,omitempty"`
	Service       string          `json:"service"`
	OriginRequest json.RawMessage `json:"originRequest,omitempty"`
}

// tunnelConfig holds the whole configuration object so keys other than ingress are written back untouched.
type tunnelConfig struct {
	rest    map[string]json.RawMessage
	Ingress []ingressRule
}

func (c *cfClient) readConfig(ctx context.Context, s cfScope) (tunnelConfig, error) {
	var res struct {
		Config map[string]json.RawMessage `json:"config"`
	}
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", s.Account, s.Tunnel)
	if err := c.do(ctx, http.MethodGet, path, nil, &res); err != nil {
		return tunnelConfig{}, err
	}
	cfg := tunnelConfig{rest: map[string]json.RawMessage{}}
	for k, v := range res.Config {
		if k == "ingress" {
			if err := json.Unmarshal(v, &cfg.Ingress); err != nil {
				return tunnelConfig{}, fmt.Errorf("decoding tunnel ingress: %w", err)
			}
			continue
		}
		cfg.rest[k] = v
	}
	return cfg, nil
}

func (c *cfClient) writeConfig(ctx context.Context, s cfScope, cfg tunnelConfig) error {
	out := map[string]any{}
	for k, v := range cfg.rest {
		out[k] = v
	}
	out["ingress"] = cfg.Ingress
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", s.Account, s.Tunnel)
	return c.do(ctx, http.MethodPut, path, map[string]any{"config": out}, nil)
}

// isCatchAll is the hostname-less, path-less rule Cloudflare requires last.
func isCatchAll(r ingressRule) bool { return r.Hostname == "" && r.Path == "" }

// hasHostname reports whether any rule, whatever its path, already routes host.
func hasHostname(rules []ingressRule, host string) bool {
	for _, r := range rules {
		if r.Hostname == host {
			return true
		}
	}
	return false
}

// withRule returns rules with host routed to service, inserted before the existing catch-all so that one
// stays last. Every existing rule is kept as it was; with no catch-all, the required one is appended.
func withRule(rules []ingressRule, host, service string) []ingressRule {
	rule := ingressRule{Hostname: host, Service: service}
	at := -1
	for i := len(rules) - 1; i >= 0; i-- {
		if isCatchAll(rules[i]) {
			at = i
			break
		}
	}
	out := make([]ingressRule, 0, len(rules)+2)
	if at < 0 {
		out = append(out, rules...)
		return append(out, rule, ingressRule{Service: catchAllService})
	}
	out = append(out, rules[:at]...)
	out = append(out, rule)
	return append(out, rules[at:]...)
}

// withoutRule removes only the rule that routes host to exactly service, which is the one this plugin
// wrote. A rule for the same hostname with another service, and every other rule, is kept; the
// catch-all is guaranteed to remain.
func withoutRule(rules []ingressRule, host, service string) []ingressRule {
	out := make([]ingressRule, 0, len(rules)+1)
	removed := false
	for _, r := range rules {
		if !removed && r.Hostname == host && r.Path == "" && r.Service == service {
			removed = true
			continue
		}
		out = append(out, r)
	}
	for _, r := range out {
		if isCatchAll(r) {
			return out
		}
	}
	return append(out, ingressRule{Service: catchAllService})
}

// Check reads the tunnel configuration, which proves the token, account and tunnel agree.
func (c *cfClient) Check(ctx context.Context, s cfScope) error {
	_, err := c.readConfig(ctx, s)
	return err
}

type dnsRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Comment string `json:"comment"`
}

func (s cfScope) target() string { return s.Tunnel + ".cfargotunnel.com" }

// recordsNamed lists every DNS record of any type with this exact name.
func (c *cfClient) recordsNamed(ctx context.Context, s cfScope, host string) ([]dnsRecord, error) {
	var recs []dnsRecord
	q := url.Values{"name": {host}}
	if err := c.do(ctx, http.MethodGet, "/zones/"+s.Zone+"/dns_records?"+q.Encode(), nil, &recs); err != nil {
		return nil, err
	}
	return recs, nil
}

// Expose refuses a hostname that already has an ingress rule or any DNS record: neither is ours, and
// neither is overwritten. It writes the ingress rule first, then the DNS record, so a hostname never
// resolves to a tunnel that cannot route it, and takes the rule back out if the record cannot be made.
func (c *cfClient) Expose(ctx context.Context, s cfScope, host, service, marker string) (string, error) {
	cfg, err := c.readConfig(ctx, s)
	if err != nil {
		return "", err
	}
	if hasHostname(cfg.Ingress, host) {
		return "", fmt.Errorf("%w: %s", ErrForeignRule, host)
	}
	recs, err := c.recordsNamed(ctx, s, host)
	if err != nil {
		return "", err
	}
	if len(recs) > 0 {
		return "", fmt.Errorf("%w: %s", ErrForeignDNS, host)
	}
	if err := c.writeConfig(ctx, s, tunnelConfig{rest: cfg.rest, Ingress: withRule(cfg.Ingress, host, service)}); err != nil {
		return "", err
	}
	var created dnsRecord
	body := map[string]any{"type": "CNAME", "name": host, "content": s.target(), "proxied": true, "ttl": 1, "comment": marker}
	if err := c.do(ctx, http.MethodPost, "/zones/"+s.Zone+"/dns_records", body, &created); err != nil {
		if rerr := c.takeRuleOut(ctx, s, host, service); rerr != nil {
			return "", errors.Join(err, fmt.Errorf("taking the ingress rule back out: %w", rerr))
		}
		return "", err
	}
	return created.ID, nil
}

// suspendedService is what an exposure whose target container is missing is switched to: Cloudflare
// answers 503 for the hostname, and nothing is dialled by a name that Docker's DNS could forward upstream.
const suspendedService = "http_status:503"

// SetService re-reads the configuration and changes only the rule host -> from, so a concurrent edit
// is kept and a rule someone else rewrote is left as it is.
func (c *cfClient) SetService(ctx context.Context, s cfScope, host, from, to string) error {
	cfg, err := c.readConfig(ctx, s)
	if err != nil {
		return err
	}
	changed := false
	for i, r := range cfg.Ingress {
		if !changed && r.Hostname == host && r.Path == "" && r.Service == from {
			cfg.Ingress[i].Service = to
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return c.writeConfig(ctx, s, cfg)
}

// takeRuleOut re-reads the configuration and removes only the rule this call wrote, so an edit someone
// else made since is kept instead of being overwritten by a snapshot taken earlier.
func (c *cfClient) takeRuleOut(ctx context.Context, s cfScope, host, service string) error {
	cfg, err := c.readConfig(ctx, s)
	if err != nil {
		return err
	}
	return c.writeConfig(ctx, s, tunnelConfig{rest: cfg.rest, Ingress: withoutRule(cfg.Ingress, host, service)})
}

// Unexpose deletes the DNS record only when it is the one this exposure created, then the ingress rule.
func (c *cfClient) Unexpose(ctx context.Context, s cfScope, host, service, recordID, marker string) error {
	if recordID != "" {
		var rec dnsRecord
		err := c.do(ctx, http.MethodGet, "/zones/"+s.Zone+"/dns_records/"+recordID, nil, &rec)
		var ce *cfError
		switch {
		case errors.As(err, &ce) && ce.Status == http.StatusNotFound:
		case err != nil:
			return err
		case rec.Comment == marker && strings.EqualFold(rec.Name, host) && strings.EqualFold(rec.Content, s.target()):
			if err := c.do(ctx, http.MethodDelete, "/zones/"+s.Zone+"/dns_records/"+recordID, nil, nil); err != nil {
				return err
			}
		}
	}
	return c.takeRuleOut(ctx, s, host, service)
}
