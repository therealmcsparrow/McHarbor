// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bufio"
	"context"
	"errors"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
)

// ErrMetricsUnsupported is returned when the engine cannot read the proxy's metrics endpoint.
var ErrMetricsUnsupported = errors.New("ingress: this engine cannot read proxy metrics")

// metricsEngine is the optional engine surface that reads the controller's Prometheus text. It is
// asserted on the engine rather than added to engineAPI so existing engines keep compiling.
type metricsEngine interface {
	RawMetrics(ctx context.Context, envID string) (string, error)
}

// HostMetric is the cumulative request count of one proxied hostname and the upstreams its routes
// name. Caddy labels requests by host, not by path prefix, so a host with several routes has one
// shared count and the host side counts it once per service it feeds.
type HostMetric struct {
	Host     string   `json:"host"`
	Requests float64  `json:"requests"`
	Targets  []string `json:"targets"`
	// Projects are the compose projects those upstreams belong to, which is how the host ties a
	// hostname's requests to a stack without knowing how this plugin names its upstreams.
	Projects []string `json:"projects"`
}

// IngressMetrics is the ingress-metrics read: a cumulative counter per hostname. The caller
// differences two reads for a rate, so a restart of the proxy shows as a counter that went down.
type IngressMetrics struct {
	Running bool         `json:"running"`
	Hosts   []HostMetric `json:"hosts"`
	// UpgradeRequired is set when the controller runs a Caddy that cannot label requests by host, so
	// there are no counts to read until the controller is upgraded.
	UpgradeRequired bool `json:"upgradeRequired"`
}

// metricsGlobalOption turns on Caddy's Prometheus metrics with a host label, which is what ties a
// request count to a route. The admin endpoint stays on the container's loopback.
const metricsGlobalOption = "\tmetrics {\n\t\tper_host\n\t}\n"

var (
	metricLineRe = regexp.MustCompile(`^(caddy_http_requests_total|caddy_http_request_count_total)\{([^}]*)\}\s+([0-9.eE+-]+|NaN|\+Inf)`)
	hostLabelRe  = regexp.MustCompile(`(?:^|,)host="([^"]*)"`)
)

// proxyHandler is the one handler whose series count a request. Caddy increments the request
// counter once per instrumented handler a request passes (subroute, headers, reverse_proxy, ...),
// so summing every series would count one request several times; the reverse_proxy series is the
// request that reached an upstream, which is the load a replica carries.
const proxyHandler = "reverse_proxy"

var handlerLabelRe = regexp.MustCompile(`(?:^|,)handler="([^"]*)"`)

// ParseCaddyRequestCounts sums the reverse_proxy series of caddy_http_requests_total per host (the
// older caddy_http_request_count_total only when the newer name is absent, never both). Series that
// carry no host label (the proxy was not started with per_host metrics) are ignored: a count that
// cannot be tied to a hostname cannot be tied to a service either.
func ParseCaddyRequestCounts(text string) map[string]float64 {
	byName := map[string]map[string]float64{}
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		m := metricLineRe.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		if hd := handlerLabelRe.FindStringSubmatch(m[2]); hd == nil || hd[1] != proxyHandler {
			continue
		}
		h := hostLabelRe.FindStringSubmatch(m[2])
		if h == nil || h[1] == "" {
			continue
		}
		v, err := strconv.ParseFloat(m[3], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if byName[m[1]] == nil {
			byName[m[1]] = map[string]float64{}
		}
		byName[m[1]][normalizeMetricHost(h[1])] += v
	}
	if out := byName["caddy_http_requests_total"]; len(out) > 0 {
		return out
	}
	if out := byName["caddy_http_request_count_total"]; out != nil {
		return out
	}
	return map[string]float64{}
}

func normalizeMetricHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if i := strings.LastIndexByte(h, ':'); i > 0 && !strings.Contains(h[i:], "]") {
		h = h[:i]
	}
	return h
}

// Metrics reads the proxy's request counters and ties each hostname to the upstreams of its routes.
// A hostname with no route is left out, and a missing or stopped controller reads as running:false.
func (s *Service) Metrics(ctx context.Context, envID string) (IngressMetrics, error) {
	out := IngressMetrics{Hosts: []HostMetric{}}
	c, err := s.st.controller(ctx, envID)
	if err != nil || c == nil {
		return out, err
	}
	live, err := s.eng.Inspect(ctx, envID)
	if err != nil {
		return out, err
	}
	if live == nil || !live.Running {
		return out, nil
	}
	if !ImageSupportsPerHost(c.Image) {
		out.Running, out.UpgradeRequired = true, true
		return out, nil
	}
	eng, ok := s.eng.(metricsEngine)
	if !ok {
		return out, ErrMetricsUnsupported
	}
	raw, err := eng.RawMetrics(ctx, envID)
	if err != nil {
		return out, err
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return out, err
	}
	out.Running = true
	counts := ParseCaddyRequestCounts(raw)
	targets := map[string][]string{}
	for _, r := range routes {
		if !containsString(targets[r.Host], r.Target) {
			targets[r.Host] = append(targets[r.Host], r.Target)
		}
	}
	for host, ts := range targets {
		sort.Strings(ts)
		out.Hosts = append(out.Hosts, HostMetric{Host: host, Requests: counts[host], Targets: ts})
	}
	sort.Slice(out.Hosts, func(i, j int) bool { return out.Hosts[i].Host < out.Hosts[j].Host })
	if out.Hosts, err = s.hostProjects(ctx, envID, out.Hosts); err != nil {
		return out, err
	}
	return out, nil
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// HandleMetrics answers the ingress-metrics read. GET /api/ingress/metrics?env=
func (h *Handler) HandleMetrics(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	m, err := h.svc.Metrics(r.Context(), envID)
	if err != nil {
		h.fail(w, r, err, i18n.ErrListFailed, "ingress metrics failed", "env", envID)
		return
	}
	response.OK(w, m)
}
