// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
)

// tailscalePorts are the only HTTPS ports a node can serve to a tailnet and, with funnel, to the internet.
var tailscalePorts = []int{443, 8443, 10000}

// certDomainVar is expanded by the tailscale container to the node's own MagicDNS name, so the plugin
// never needs to know the tailnet's name to write a serve configuration.
const certDomainVar = "${TS_CERT_DOMAIN}"

type tsServe struct {
	TCP         map[string]tsTCP `json:"TCP"`
	Web         map[string]tsWeb `json:"Web"`
	AllowFunnel map[string]bool  `json:"AllowFunnel,omitempty"`
}

type tsTCP struct {
	HTTPS bool `json:"HTTPS"`
}

type tsWeb struct {
	Handlers map[string]tsHandler `json:"Handlers"`
}

type tsHandler struct {
	Proxy string `json:"Proxy"`
}

// buildServeConfig renders the tailscale serve configuration for a node: each exposure becomes an
// HTTPS listener on its port proxying to the target, and a funnel exposure is also opened to the internet.
func buildServeConfig(exposures []Exposure) ([]byte, error) {
	cfg := tsServe{TCP: map[string]tsTCP{}, Web: map[string]tsWeb{}}
	for _, e := range exposures {
		if !slices.Contains(tailscalePorts, e.ListenPort) {
			return nil, fmt.Errorf("%w: listen port %d is not one tailscale serves", ErrInvalidPort, e.ListenPort)
		}
		if err := ValidTarget(e.Target); err != nil {
			return nil, fmt.Errorf("%w: %q cannot be proxied to", err, e.Target)
		}
		port := strconv.Itoa(e.ListenPort)
		key := certDomainVar + ":" + port
		cfg.TCP[port] = tsTCP{HTTPS: true}
		cfg.Web[key] = tsWeb{Handlers: map[string]tsHandler{"/": {Proxy: fmt.Sprintf("http://%s:%d", e.Target, e.Port)}}}
		if e.Funnel {
			if cfg.AllowFunnel == nil {
				cfg.AllowFunnel = map[string]bool{}
			}
			cfg.AllowFunnel[key] = true
		}
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// freeListenPort returns the requested port when it is a tailscale port nobody uses, or the first free
// one when none was requested.
func freeListenPort(used []Exposure, want int) (int, error) {
	taken := map[int]bool{}
	for _, e := range used {
		taken[e.ListenPort] = true
	}
	if want != 0 {
		if !slices.Contains(tailscalePorts, want) {
			return 0, fmt.Errorf("%w: %d is not one of 443, 8443, 10000", ErrInvalidPort, want)
		}
		if taken[want] {
			return 0, ErrPortsExhausted
		}
		return want, nil
	}
	for _, p := range tailscalePorts {
		if !taken[p] {
			return p, nil
		}
	}
	return 0, ErrPortsExhausted
}
