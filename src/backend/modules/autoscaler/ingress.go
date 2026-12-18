// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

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
	ingressCallTimeout = 30 * time.Second
	maxIngressResponse = 1 << 20
)

// ErrNoIngress means no loaded plugin declares an ingress-metrics capability, or the loop has
// nobody to call it as.
var ErrNoIngress = errors.New("autoscaler: no ingress plugin is available")

// HostMetric is one proxied hostname's cumulative request count and the upstreams its routes name.
type HostMetric struct {
	Host     string   `json:"host"`
	Requests float64  `json:"requests"`
	Targets  []string `json:"targets"`
}

// IngressMetrics is what a proxy reports: its hostnames' counters, and whether its controller is too
// old to count requests per host at all, which only an upgrade of the controller can fix.
type IngressMetrics struct {
	Hosts           []HostMetric
	UpgradeRequired bool
}

// NoticeControllerUpgrade is the policy notice that says the proxy's controller must be upgraded
// before a request-rate target can be read.
const NoticeControllerUpgrade = "controller_upgrade"

// IngressReader is what the loop needs from a reverse proxy: request counters and the call that
// puts a service's replicas behind one name. userID is the operator the plugin judges the call as.
type IngressReader interface {
	HostMetrics(ctx context.Context, userID, envID string) (IngressMetrics, error)
	SyncUpstream(ctx context.Context, userID, envID, project, service string) (alias string, err error)
	// ReleaseUpstream undoes SyncUpstream: routes go back to a single replica, which keeps
	// working with no autoscaler left to keep the shared name's members attached.
	ReleaseUpstream(ctx context.Context, userID, envID, project, service string) error
}

// ErrIngressNotReady wraps a refusal with status 409: the plugin is loaded but has nothing to act
// on, such as an environment with no proxy installed. It is not a fault worth showing an operator.
var ErrIngressNotReady = errors.New("autoscaler: the ingress plugin has no proxy to act on here")

// PluginRouteServer is the live plugin router, which serves only plugin routes.
type PluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// UserResolver loads the operator a background call acts as.
type UserResolver interface {
	ValidateUserByIDContext(ctx context.Context, userID string) (*auth.User, error)
}

// PluginIngress calls the first loaded ingress-metrics plugin's routes in-process as an operator, so
// the plugin's own permission middleware judges each call: an operator who lost ingress.view
// no longer feeds the autoscaler a request rate, and the loop falls back to CPU and memory.
type PluginIngress struct {
	plugins PluginRouteServer
	decls   func() []plugincaps.Capability
	users   UserResolver
}

// NewPluginIngress builds the client; any argument may be nil, which makes every call fail with ErrNoIngress.
func NewPluginIngress(plugins PluginRouteServer, decls func() []plugincaps.Capability, users UserResolver) *PluginIngress {
	return &PluginIngress{plugins: plugins, decls: decls, users: users}
}

var _ IngressReader = (*PluginIngress)(nil)

func (p *PluginIngress) decl() (plugincaps.Capability, bool) {
	if p == nil || p.plugins == nil || p.decls == nil || p.users == nil {
		return plugincaps.Capability{}, false
	}
	ds := p.decls()
	if len(ds) == 0 {
		return plugincaps.Capability{}, false
	}
	return ds[0], true
}

// HostMetrics reads the request counters of one environment's proxy.
func (p *PluginIngress) HostMetrics(ctx context.Context, userID, envID string) (IngressMetrics, error) {
	d, ok := p.decl()
	if !ok {
		return IngressMetrics{}, ErrNoIngress
	}
	var out struct {
		Running         bool         `json:"running"`
		Hosts           []HostMetric `json:"hosts"`
		UpgradeRequired bool         `json:"upgradeRequired"`
	}
	if err := p.call(ctx, userID, http.MethodGet, d.Routes["metrics"], envID, nil, &out); err != nil {
		return IngressMetrics{}, err
	}
	if !out.Running {
		return IngressMetrics{}, nil
	}
	return IngressMetrics{Hosts: out.Hosts, UpgradeRequired: out.UpgradeRequired}, nil
}

// SyncUpstream asks the plugin to put every replica of project's service behind one proxy name and
// returns that name, which routes then name as their upstream.
func (p *PluginIngress) SyncUpstream(ctx context.Context, userID, envID, project, service string) (string, error) {
	d, ok := p.decl()
	if !ok {
		return "", ErrNoIngress
	}
	body, err := json.Marshal(map[string]string{"project": project, "service": service})
	if err != nil {
		return "", fmt.Errorf("encoding the upstream request: %w", err)
	}
	var out struct {
		Alias string `json:"alias"`
	}
	if err := p.call(ctx, userID, http.MethodPost, d.Routes["upstream"], envID, body, &out); err != nil {
		return "", err
	}
	return out.Alias, nil
}

// ReleaseUpstream asks the plugin to point routes that name the service's shared name back at one replica.
func (p *PluginIngress) ReleaseUpstream(ctx context.Context, userID, envID, project, service string) error {
	d, ok := p.decl()
	if !ok {
		return ErrNoIngress
	}
	body, err := json.Marshal(map[string]any{"project": project, "service": service, "release": true})
	if err != nil {
		return fmt.Errorf("encoding the upstream release: %w", err)
	}
	return p.call(ctx, userID, http.MethodPost, d.Routes["upstream"], envID, body, nil)
}

type recorder struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (d *recorder) Header() http.Header { return d.header }

func (d *recorder) WriteHeader(status int) {
	if d.status == 0 {
		d.status = status
	}
}

func (d *recorder) Write(b []byte) (int, error) {
	if d.status == 0 {
		d.status = http.StatusOK
	}
	if d.body.Len()+len(b) > maxIngressResponse {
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

// call serves one plugin route the way the /api mount hands it to the plugin router.
func (p *PluginIngress) call(ctx context.Context, userID, method, route, envID string, body []byte, into any) error {
	if userID == "" {
		return ErrNoIngress
	}
	user, err := p.users.ValidateUserByIDContext(ctx, userID)
	if err != nil || user == nil {
		return fmt.Errorf("loading the operator the ingress call acts as: %w", errors.Join(ErrNoIngress, err))
	}
	ctx, cancel := context.WithTimeout(ctx, ingressCallTimeout)
	defer cancel()
	ctx = context.WithValue(ctx, auth.UserContextKey, user)
	rctx := chi.NewRouteContext()
	rctx.RoutePath = strings.TrimPrefix(route, "/api")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req, err := http.NewRequestWithContext(ctx, method, route+"?"+url.Values{"env": {envID}}.Encode(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building the ingress request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &recorder{header: http.Header{}}
	p.plugins.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.overflow {
		return errors.New("the ingress plugin answered with an oversized body")
	}
	var env envelope
	if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = strings.TrimSpace(env.Code)
		}
		if msg == "" {
			msg = fmt.Sprintf("the ingress plugin refused the request (%d)", rec.status)
		}
		if rec.status == http.StatusConflict {
			return fmt.Errorf("%w: %s", ErrIngressNotReady, redact.ErrorDetail(msg))
		}
		return errors.New(redact.ErrorDetail(msg))
	}
	if into == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return errors.New("the ingress plugin answered with an unreadable body")
	}
	return nil
}
