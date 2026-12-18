// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package pluginhostnames implements the hostnames contract over the plugins' declared
// hostname-provider capabilities: it calls a provider's request, status and release routes
// in-process, as a named operator, so the plugin's own permission middleware judges each call.
//
// Layer: host.
package pluginhostnames

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/hostnames"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

const (
	callTimeout = 60 * time.Second
	maxResponse = 1 << 20
)

// RouteServer is the live plugin router, which serves only plugin routes.
type RouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// Client is a hostnames.Port over the plugin router and the capability declarations.
type Client struct {
	plugins RouteServer
	decls   func() []plugincaps.Capability
}

// New builds a Client; a nil router or lookup leaves every provider unavailable.
func New(plugins RouteServer, decls func() []plugincaps.Capability) *Client {
	return &Client{plugins: plugins, decls: decls}
}

var _ hostnames.Port = (*Client)(nil)

// Providers lists every plugin that declares a hostname-provider, sorted by slug.
func (c *Client) Providers() []hostnames.Provider {
	out := []hostnames.Provider{}
	if c == nil || c.plugins == nil || c.decls == nil {
		return out
	}
	seen := map[string]bool{}
	for _, d := range c.decls() {
		if !seen[d.Plugin] {
			seen[d.Plugin] = true
			out = append(out, hostnames.Provider{Plugin: d.Plugin})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Plugin < out[j].Plugin })
	return out
}

func (c *Client) decl(plugin string) (plugincaps.Capability, bool) {
	if c == nil || c.plugins == nil || c.decls == nil || plugin == "" {
		return plugincaps.Capability{}, false
	}
	for _, d := range c.decls() {
		if d.Plugin == plugin {
			return d, true
		}
	}
	return plugincaps.Capability{}, false
}

type reply struct {
	Hostname string `json:"hostname"`
	URL      string `json:"url"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
}

// Request asks provider to publish hostname in envID, proxied to up.
func (c *Client) Request(ctx context.Context, userID, provider, envID, hostname string, up hostnames.Upstream) (hostnames.Lease, error) {
	d, ok := c.decl(provider)
	if !ok {
		return hostnames.Lease{}, hostnames.ErrUnavailable
	}
	body, err := json.Marshal(map[string]any{
		"hostname": hostname,
		"upstream": map[string]any{"target": up.Target, "port": up.Port},
	})
	if err != nil {
		return hostnames.Lease{}, fmt.Errorf("encoding the hostname request: %w", err)
	}
	var out reply
	if err := c.call(ctx, userID, http.MethodPost, d.Routes["request"], envID, "", body, &out); err != nil {
		return hostnames.Lease{}, err
	}
	return lease(d.Plugin, envID, hostname, out), nil
}

// Status re-reads the provisioning state of a held lease.
func (c *Client) Status(ctx context.Context, userID string, l hostnames.Lease) (hostnames.Lease, error) {
	d, ok := c.decl(l.Plugin)
	if !ok {
		return l, hostnames.ErrUnavailable
	}
	var out reply
	if err := c.call(ctx, userID, http.MethodGet, d.Routes["status"], l.EnvironmentID, l.Hostname, nil, &out); err != nil {
		return l, err
	}
	return lease(l.Plugin, l.EnvironmentID, l.Hostname, out), nil
}

// Release gives a held lease back to the plugin that holds it.
func (c *Client) Release(ctx context.Context, userID string, l hostnames.Lease) error {
	d, ok := c.decl(l.Plugin)
	if !ok {
		return hostnames.ErrUnavailable
	}
	return c.call(ctx, userID, http.MethodDelete, d.Routes["release"], l.EnvironmentID, l.Hostname, nil, nil)
}

// lease builds the lease a reply describes. A provider that names no URL is served over
// https on the hostname it was given, which is how a proxy with certificates publishes it.
func lease(plugin, envID, asked string, r reply) hostnames.Lease {
	host := strings.TrimSpace(r.Hostname)
	if host == "" {
		host = asked
	}
	link := strings.TrimSpace(r.URL)
	if link == "" && host != "" {
		link = "https://" + host
	}
	status := r.Status
	switch status {
	case hostnames.StatusActive, hostnames.StatusFailed:
	default:
		status = hostnames.StatusPending
	}
	return hostnames.Lease{Plugin: plugin, EnvironmentID: envID, Hostname: host, URL: link, Status: status, Detail: r.Detail}
}

type capture struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (d *capture) Header() http.Header { return d.header }

func (d *capture) WriteHeader(status int) {
	if d.status == 0 {
		d.status = status
	}
}

func (d *capture) Write(b []byte) (int, error) {
	if d.status == 0 {
		d.status = http.StatusOK
	}
	if d.body.Len()+len(b) > maxResponse {
		d.overflow = true
		return len(b), nil
	}
	return d.body.Write(b)
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

// call serves one provider route the way the /api mount hands it to the plugin router. A
// refusal becomes a RefusalError whose message is the plugin's own, redacted.
func (c *Client) call(ctx context.Context, userID, method, route, envID, hostname string, body []byte, into any) error {
	if strings.TrimSpace(userID) == "" {
		return &hostnames.RefusalError{Message: "a hostname call needs the operator it runs as"}
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: userID})
	rctx := chi.NewRouteContext()
	rctx.RoutePath = strings.TrimPrefix(route, "/api")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	q := url.Values{"env": {envID}}
	if hostname != "" {
		q.Set("hostname", hostname)
	}
	req, err := http.NewRequestWithContext(ctx, method, route+"?"+q.Encode(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building the hostname request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &capture{header: http.Header{}}
	c.plugins.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.overflow {
		return &hostnames.RefusalError{Message: "the hostname provider answered with an oversized body"}
	}
	var env envelope
	if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = strings.TrimSpace(env.Code)
		}
		if msg == "" {
			msg = fmt.Sprintf("the hostname provider refused the request (%d)", rec.status)
		}
		return &hostnames.RefusalError{Message: redact.ErrorDetail(msg)}
	}
	if into == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return &hostnames.RefusalError{Message: "the hostname provider answered with an unreadable body"}
	}
	return nil
}
