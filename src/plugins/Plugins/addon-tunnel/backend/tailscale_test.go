// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestServeConfigProxiesEachExposureAndOpensFunnelOnlyWhereAsked(t *testing.T) {
	raw, err := buildServeConfig([]Exposure{
		{Target: "web", Port: 8080, ListenPort: 443, Funnel: true},
		{Target: "grafana", Port: 3000, ListenPort: 8443},
	})
	if err != nil {
		t.Fatal(err)
	}
	var cfg tsServe
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.TCP["443"].HTTPS || !cfg.TCP["8443"].HTTPS {
		t.Fatalf("TCP = %+v", cfg.TCP)
	}
	if got := cfg.Web["${TS_CERT_DOMAIN}:443"].Handlers["/"].Proxy; got != "http://web:8080" {
		t.Fatalf("443 proxies to %q", got)
	}
	if got := cfg.Web["${TS_CERT_DOMAIN}:8443"].Handlers["/"].Proxy; got != "http://grafana:3000" {
		t.Fatalf("8443 proxies to %q", got)
	}
	if !cfg.AllowFunnel["${TS_CERT_DOMAIN}:443"] || cfg.AllowFunnel["${TS_CERT_DOMAIN}:8443"] {
		t.Fatalf("funnel = %+v", cfg.AllowFunnel)
	}
}

func TestServeConfigWithNoExposuresIsEmptyButValid(t *testing.T) {
	raw, err := buildServeConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	var cfg tsServe
	if err := json.Unmarshal(raw, &cfg); err != nil || len(cfg.Web) != 0 || cfg.AllowFunnel != nil {
		t.Fatalf("cfg = %+v err = %v", cfg, err)
	}
}

func TestServeConfigRefusesAPortTailscaleDoesNotServe(t *testing.T) {
	if _, err := buildServeConfig([]Exposure{{Target: "web", Port: 80, ListenPort: 8080}}); !errors.Is(err, ErrInvalidPort) {
		t.Fatalf("err = %v", err)
	}
}

func TestServeConfigNeverProxiesToAnAddressOrHostAlias(t *testing.T) {
	for _, target := range []string{"192.168.1.10", "localhost", "host.docker.internal", "web:80"} {
		if _, err := buildServeConfig([]Exposure{{Target: target, Port: 80, ListenPort: 443}}); !errors.Is(err, ErrInvalidTarget) {
			t.Errorf("target %q: err = %v", target, err)
		}
	}
}

func TestFreeListenPortPicksTheFirstFreeAndRunsOut(t *testing.T) {
	used := []Exposure{{ListenPort: 443}}
	if p, err := freeListenPort(used, 0); err != nil || p != 8443 {
		t.Fatalf("got %d %v", p, err)
	}
	if _, err := freeListenPort(used, 443); !errors.Is(err, ErrPortsExhausted) {
		t.Fatalf("a taken port was handed out: %v", err)
	}
	if _, err := freeListenPort(used, 9000); !errors.Is(err, ErrInvalidPort) {
		t.Fatalf("a non-tailscale port was accepted: %v", err)
	}
	full := []Exposure{{ListenPort: 443}, {ListenPort: 8443}, {ListenPort: 10000}}
	if _, err := freeListenPort(full, 0); !errors.Is(err, ErrPortsExhausted) {
		t.Fatalf("err = %v", err)
	}
}
