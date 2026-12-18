// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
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

// ErrNoIngress means no loaded plugin declares both ingress-metrics and ingress-sleep, or the call has
// nobody to act as.
var ErrNoIngress = errors.New("stacksleep: no ingress plugin can park routes")

// ErrNoRoute means the plugin has no route that fronts the stack, or no proxy installed to carry one.
var ErrNoRoute = errors.New("stacksleep: no ingress route fronts the stack")

// HostMetric is one proxied hostname's cumulative request count and the compose projects it fronts.
type HostMetric struct {
	Host     string   `json:"host"`
	Requests float64  `json:"requests"`
	Projects []string `json:"projects"`
}

// Ingress is what scale-to-zero needs from a reverse proxy: the request counters that say a stack is
// idle, and the call that parks its routes behind the wake handler or gives them back. userID is the
// operator the plugin judges each call as.
type Ingress interface {
	Available() bool
	Hosts(ctx context.Context, userID, envID string) ([]HostMetric, error)
	Park(ctx context.Context, userID, envID, project, wakeURL, token string) error
	Release(ctx context.Context, userID, envID, project string) error
	// Probe reports whether every parked route of the project answers on its target, as the proxy sees it;
	// unsupported says the proxy cannot probe at all, so ready says nothing.
	Probe(ctx context.Context, userID, envID, project string) (ready, unsupported bool, err error)
	// WakeMembers lists who is on the environment's wake network now, as Docker reports it.
	WakeMembers(ctx context.Context, userID, envID string) ([]WakeEndpoint, error)
}

// WakeEndpoint is a container on the plugin's wake network: its id, address, name and compose project.
type WakeEndpoint struct {
	ContainerID string `json:"containerId"`
	IP          string `json:"ip"`
	Name        string `json:"name"`
	Project     string `json:"project"`
}

// stackRequests sums the counters of the hosts that front project, and reports whether any does.
func stackRequests(hosts []HostMetric, project string) (sum float64, routed bool, names []string) {
	for _, h := range hosts {
		if slices.Contains(h.Projects, project) {
			sum += h.Requests
			routed = true
			names = append(names, h.Host)
		}
	}
	return sum, routed, names
}

// PluginRouteServer is the live plugin router, which serves only plugin routes.
type PluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// UserResolver loads the operator a background call acts as.
type UserResolver interface {
	ValidateUserByIDContext(ctx context.Context, userID string) (*auth.User, error)
}

// PluginIngress calls one plugin's ingress-metrics and ingress-sleep routes in-process as an operator,
// so the plugin's own permission middleware judges each call. Both must come from the same plugin:
// counts from one proxy say nothing about routes parked on another.
type PluginIngress struct {
	plugins PluginRouteServer
	metrics func() []plugincaps.Capability
	sleeps  func() []plugincaps.Capability
	users   UserResolver
}

// NewPluginIngress builds the client; any nil argument makes it unavailable.
func NewPluginIngress(plugins PluginRouteServer, metrics, sleeps func() []plugincaps.Capability, users UserResolver) *PluginIngress {
	return &PluginIngress{plugins: plugins, metrics: metrics, sleeps: sleeps, users: users}
}

var _ Ingress = (*PluginIngress)(nil)

// routes returns the metrics and sleep routes of the first plugin that declares both.
func (p *PluginIngress) routes() (metrics, sleep string, ok bool) {
	if p == nil || p.plugins == nil || p.metrics == nil || p.sleeps == nil || p.users == nil {
		return "", "", false
	}
	for _, s := range p.sleeps() {
		for _, m := range p.metrics() {
			if m.Plugin == s.Plugin {
				return m.Routes["metrics"], s.Routes["sleep"], true
			}
		}
	}
	return "", "", false
}

// Available reports whether a loaded plugin can both count requests and park routes.
func (p *PluginIngress) Available() bool {
	_, _, ok := p.routes()
	return ok
}

// Hosts reads the request counters of one environment's proxy. A stopped or missing proxy reads as no hosts.
func (p *PluginIngress) Hosts(ctx context.Context, userID, envID string) ([]HostMetric, error) {
	route, _, ok := p.routes()
	if !ok {
		return nil, ErrNoIngress
	}
	var out struct {
		Running bool         `json:"running"`
		Hosts   []HostMetric `json:"hosts"`
	}
	if err := p.call(ctx, userID, http.MethodGet, route, envID, nil, &out); err != nil {
		return nil, err
	}
	if !out.Running {
		return nil, nil
	}
	return out.Hosts, nil
}

// sleepReply is the plugin's answer to a park, release or probe.
type sleepReply struct {
	Wake        []WakeEndpoint `json:"wake"`
	Ready       bool           `json:"ready"`
	Unsupported bool           `json:"unsupported"`
}

// Park points every route that fronts project at the wake handler.
func (p *PluginIngress) Park(ctx context.Context, userID, envID, project, wakeURL, token string) error {
	_, err := p.sleep(ctx, userID, envID, map[string]any{"project": project, "wakeUrl": wakeURL, "token": token})
	return err
}

// WakeMembers asks the plugin who is on the wake network now.
func (p *PluginIngress) WakeMembers(ctx context.Context, userID, envID string) ([]WakeEndpoint, error) {
	out, err := p.sleep(ctx, userID, envID, map[string]any{"members": true})
	return out.Wake, err
}

// Release gives the routes of project back to the stack.
func (p *PluginIngress) Release(ctx context.Context, userID, envID, project string) error {
	_, err := p.sleep(ctx, userID, envID, map[string]any{"project": project, "release": true})
	return err
}

// Probe asks whether the parked routes of project answer on their targets.
func (p *PluginIngress) Probe(ctx context.Context, userID, envID, project string) (bool, bool, error) {
	out, err := p.sleep(ctx, userID, envID, map[string]any{"project": project, "probe": true})
	return out.Ready, out.Unsupported, err
}

func (p *PluginIngress) sleep(ctx context.Context, userID, envID string, body map[string]any) (sleepReply, error) {
	var out sleepReply
	_, route, ok := p.routes()
	if !ok {
		return out, ErrNoIngress
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return out, fmt.Errorf("encoding the sleep request: %w", err)
	}
	err = p.call(ctx, userID, http.MethodPost, route, envID, raw, &out)
	return out, err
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

// call serves one plugin route the way the /api mount hands it to the plugin router. A 409 means the
// plugin has nothing to act on (no proxy, or no route for the project), which is ErrNoRoute.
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
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Code    string          `json:"code"`
		Error   string          `json:"error"`
	}
	if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil || rec.status >= http.StatusBadRequest || !env.Success {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = strings.TrimSpace(env.Code)
		}
		if msg == "" {
			msg = fmt.Sprintf("the ingress plugin refused the request (%d)", rec.status)
		}
		if rec.status == http.StatusConflict {
			return fmt.Errorf("%w: %s", ErrNoRoute, redact.ErrorDetail(msg))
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
