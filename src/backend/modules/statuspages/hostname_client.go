// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

const (
	hostnameCallTimeout = 60 * time.Second
	maxHostnameResponse = 1 << 20
)

// ErrNoUpstream means McHarbor cannot name a container a proxy could reach it through.
var ErrNoUpstream = errors.New("this server does not run in a container on a reachable environment")

// Upstream is where a proxy reaches McHarbor: a container name and port on one environment.
type Upstream struct {
	EnvironmentID string
	Target        string
	Port          int
}

// UpstreamResolver names McHarbor's own address for a provider to proxy to.
type UpstreamResolver interface {
	Upstream(ctx context.Context) (Upstream, error)
}

// PluginRouteServer is the live plugin router, which serves only plugin routes.
type PluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// PluginHostnames calls the first loaded hostname-provider's routes in-process as the
// operator editing the page, so the plugin's own permission middleware judges each call.
type PluginHostnames struct {
	plugins  PluginRouteServer
	decls    func() []plugincaps.Capability
	upstream UpstreamResolver
}

// NewPluginHostnames builds a provider over the plugin router, the declaration lookup and
// the upstream resolver; any of them may be nil, which makes the provider unavailable.
func NewPluginHostnames(plugins PluginRouteServer, decls func() []plugincaps.Capability, upstream UpstreamResolver) *PluginHostnames {
	return &PluginHostnames{plugins: plugins, decls: decls, upstream: upstream}
}

// Available reports whether any loaded plugin declares a hostname-provider.
func (p *PluginHostnames) Available() bool {
	return p != nil && p.plugins != nil && p.upstream != nil && p.decls != nil && len(p.decls()) > 0
}

func (p *PluginHostnames) declFor(plugin string) (plugincaps.Capability, bool) {
	if p.decls == nil {
		return plugincaps.Capability{}, false
	}
	for _, d := range p.decls() {
		if plugin == "" || d.Plugin == plugin {
			return d, true
		}
	}
	return plugincaps.Capability{}, false
}

type hostnameReply struct {
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// Request asks the first provider to proxy hostname to McHarbor.
func (p *PluginHostnames) Request(ctx context.Context, hostname string) (HostnameState, error) {
	decl, ok := p.declFor("")
	if !ok {
		return HostnameState{}, ErrHostnameUnavailable
	}
	up, err := p.upstream.Upstream(ctx)
	if err != nil {
		return HostnameState{}, err
	}
	body, err := json.Marshal(map[string]any{
		"hostname": hostname,
		"upstream": map[string]any{"target": up.Target, "port": up.Port},
	})
	if err != nil {
		return HostnameState{}, fmt.Errorf("encoding the hostname request: %w", err)
	}
	var out hostnameReply
	if err := p.call(ctx, decl, http.MethodPost, decl.Routes["request"], up.EnvironmentID, "", body, &out); err != nil {
		return HostnameState{}, err
	}
	return HostnameState{Plugin: decl.Plugin, EnvironmentID: up.EnvironmentID, Status: normalizeStatus(out.Status), Detail: out.Detail}, nil
}

// Status reads a held hostname's state from the plugin that holds it.
func (p *PluginHostnames) Status(ctx context.Context, held HostnameState, hostname string) (HostnameState, error) {
	decl, ok := p.declFor(held.Plugin)
	if !ok {
		return held, ErrHostnameUnavailable
	}
	var out hostnameReply
	if err := p.call(ctx, decl, http.MethodGet, decl.Routes["status"], held.EnvironmentID, hostname, nil, &out); err != nil {
		return held, err
	}
	held.Status, held.Detail = normalizeStatus(out.Status), out.Detail
	return held, nil
}

// Release gives hostname back to the plugin that holds it.
func (p *PluginHostnames) Release(ctx context.Context, held HostnameState, hostname string) error {
	decl, ok := p.declFor(held.Plugin)
	if !ok {
		return ErrHostnameUnavailable
	}
	return p.call(ctx, decl, http.MethodDelete, decl.Routes["release"], held.EnvironmentID, hostname, nil, nil)
}

func normalizeStatus(s string) string {
	switch s {
	case HostnameActive, HostnameFailed:
		return s
	}
	return HostnamePending
}

type hostnameResponse struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (d *hostnameResponse) Header() http.Header { return d.header }

func (d *hostnameResponse) WriteHeader(status int) {
	if d.status == 0 {
		d.status = status
	}
}

func (d *hostnameResponse) Write(b []byte) (int, error) {
	if d.status == 0 {
		d.status = http.StatusOK
	}
	if d.body.Len()+len(b) > maxHostnameResponse {
		d.overflow = true
		return len(b), nil
	}
	return d.body.Write(b)
}

type hostnameEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

// call serves one provider route the way the /api mount hands it to the plugin router. A
// refusal becomes a ProviderError whose message is the plugin's own, redacted.
func (p *PluginHostnames) call(ctx context.Context, decl plugincaps.Capability, method, route, envID, hostname string, body []byte, into any) error {
	user := auth.UserFromContext(ctx)
	if user == nil || user.ID == "" {
		return &ProviderError{Message: "a hostname call needs the requesting operator"}
	}
	ctx, cancel := context.WithTimeout(ctx, hostnameCallTimeout)
	defer cancel()
	ctx = context.WithValue(ctx, auth.UserContextKey, user)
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
	rec := &hostnameResponse{header: http.Header{}}
	p.plugins.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.overflow {
		return &ProviderError{Message: "the hostname provider answered with an oversized body"}
	}
	var env hostnameEnvelope
	if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = strings.TrimSpace(env.Code)
		}
		if msg == "" {
			msg = fmt.Sprintf("the hostname provider refused the request (%d)", rec.status)
		}
		return &ProviderError{Message: redact.ErrorDetail(msg)}
	}
	if into == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return &ProviderError{Message: "the hostname provider answered with an unreadable body"}
	}
	return nil
}
