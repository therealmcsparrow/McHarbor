// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"testing"
)

func cfInput() TunnelInput {
	return TunnelInput{Name: "edge", Provider: ProviderCloudflare, Placement: PlacementEnvironment, TokenSecret: "cf-connector",
		APITokenSecret: "cf-api", AccountID: testAccount, TunnelID: testTunnel, ZoneID: testZone, ZoneName: "example.com"}
}

func tsInput() TunnelInput {
	return TunnelInput{Name: "home", Provider: ProviderTailscale, Placement: PlacementStack, Stack: "shop",
		TokenSecret: "ts-key", NodeName: "shop", TailnetDomain: "tail1234.ts.net"}
}

func TestValidInputsPass(t *testing.T) {
	for name, in := range map[string]TunnelInput{"cloudflare": cfInput(), "tailscale": tsInput()} {
		if err := in.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCloudflareConfigIsValidatedField(t *testing.T) {
	cases := map[string]func(*TunnelInput){
		"account id too short":     func(in *TunnelInput) { in.AccountID = "abc" },
		"tunnel id not a uuid":     func(in *TunnelInput) { in.TunnelID = "not-a-uuid" },
		"zone id not hex":          func(in *TunnelInput) { in.ZoneID = "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz" },
		"zone name not a hostname": func(in *TunnelInput) { in.ZoneName = "Example" },
		"no api token secret":      func(in *TunnelInput) { in.APITokenSecret = "" },
		"tailscale field set":      func(in *TunnelInput) { in.NodeName = "shop" },
		"connector secret blank":   func(in *TunnelInput) { in.TokenSecret = "" },
		"secret holds a literal":   func(in *TunnelInput) { in.TokenSecret = "ey J raw token" },
	}
	for name, mutate := range cases {
		in := cfInput()
		mutate(&in)
		if err := in.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestTailscaleConfigIsValidatedField(t *testing.T) {
	cases := map[string]func(*TunnelInput){
		"node name has a dot":     func(in *TunnelInput) { in.NodeName = "shop.tail" },
		"node name missing":       func(in *TunnelInput) { in.NodeName = "" },
		"tailnet not ts.net":      func(in *TunnelInput) { in.TailnetDomain = "example.com" },
		"tailnet missing":         func(in *TunnelInput) { in.TailnetDomain = "" },
		"cloudflare field set":    func(in *TunnelInput) { in.ZoneName = "example.com" },
		"cloudflare api secret":   func(in *TunnelInput) { in.APITokenSecret = "cf-api" },
		"stack placement no name": func(in *TunnelInput) { in.Stack = "" },
	}
	for name, mutate := range cases {
		in := tsInput()
		mutate(&in)
		if err := in.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestPlacementAndProviderAreClosedSets(t *testing.T) {
	in := cfInput()
	in.Placement = "host"
	if err := in.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("placement: %v", err)
	}
	in = cfInput()
	in.Provider = "ngrok"
	if err := in.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("provider: %v", err)
	}
	in = cfInput()
	in.Stack = "shop"
	if err := in.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("a stack on an environment placement must be refused: %v", err)
	}
}

func TestNormalizeTrimsAndLowerCases(t *testing.T) {
	in := cfInput()
	in.Name, in.Provider, in.ZoneName, in.AccountID = " EDGE ", "Cloudflare", "Example.COM", " "+testAccount+" "
	in.Normalize()
	if err := in.Validate(); err != nil {
		t.Fatalf("normalised input rejected: %v", err)
	}
}

func TestHostTargetAndPortValidation(t *testing.T) {
	for _, h := range []string{"", "localhost", "App.example.com", "a..b.com", "-a.example.com", "a b.example.com"} {
		if ValidHost(h) == nil {
			t.Errorf("host %q accepted", h)
		}
	}
	if ValidHost("app.example.com") != nil {
		t.Error("a valid host was refused")
	}
	for _, target := range []string{"", "http://web", "web:80", "web/x", "-web", "10.0.0.5", "192.168.1.20", "::1", "127.0.0.1",
		"localhost", "host.docker.internal", "Host.Docker.Internal", "gateway.docker.internal", "host-gateway"} {
		if ValidTarget(target) == nil {
			t.Errorf("target %q accepted", target)
		}
	}
	if ValidTarget("shop-web_1") != nil || ValidPort(0) == nil || ValidPort(65536) == nil || ValidPort(8080) != nil {
		t.Error("target or port validation is wrong")
	}
}

func TestServesHost(t *testing.T) {
	cf := cfTunnel()
	for host, want := range map[string]bool{"example.com": true, "app.example.com": true, "a.b.example.com": true, "notexample.com": false, "example.org": false} {
		if cf.ServesHost(host) != want {
			t.Errorf("cloudflare %s: want %v", host, want)
		}
	}
	ts := tsTunnel()
	if !ts.ServesHost("shop.tail1234.ts.net") {
		t.Error("the node's own MagicDNS name was refused")
	}
	for _, other := range []string{"other.tail1234.ts.net", "shop.evil.ts.net", "shop.example.com", "shop"} {
		if ts.ServesHost(other) {
			t.Errorf("%s matched a node that is shop.tail1234.ts.net", other)
		}
	}
	ts.TailnetDomain = ""
	if ts.ServesHost("shop.tail1234.ts.net") || ts.ServesHost("shop.anything.example") {
		t.Error("without the tailnet domain a node must match nothing, never just the first label")
	}
}
