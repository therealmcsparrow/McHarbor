// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

const (
	readTok  = "READ_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pushTokA = "PUSHA_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	pushTokB = "PUSHB_cccccccccccccccccccccccccccccccccccccccccc"
)

// block returns the body of the first nginx block whose header line contains header.
func block(t *testing.T, conf, header string) string {
	t.Helper()
	start := strings.Index(conf, header)
	if start < 0 {
		t.Fatalf("no block %q in:\n%s", header, conf)
	}
	depth := 0
	for i := start; i < len(conf); i++ {
		switch conf[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return conf[start : i+1]
			}
		}
	}
	t.Fatalf("block %q never closes", header)
	return ""
}

func render(t *testing.T) string {
	t.Helper()
	conf, err := renderGateway(gatewayConfig{ReadToken: readTok, Push: map[string]string{pushTokA: "enva", pushTokB: "envb"}, Upstream: lokiUpstream})
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

func mustCompileNginx(t *testing.T, pattern string) *regexp.Regexp {
	t.Helper()
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatalf("pattern %q: %v", pattern, err)
	}
	return re
}

const connectCred = "Bearer upstream-secret-ABC.123"

func renderConnect(t *testing.T, single bool) string {
	t.Helper()
	conf, err := renderGateway(gatewayConfig{Push: map[string]string{pushTokA: "enva"}, Upstream: "https://loki.example.com:443",
		UpstreamAuth: connectCred, SingleTenant: single})
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

// TestGatewayTerminatesTLS: the published port speaks TLS with the store's pinned certificate.
func TestGatewayTerminatesTLS(t *testing.T) {
	srv := block(t, render(t), "    server {")
	for _, want := range []string{"listen 3100 ssl;", "ssl_certificate " + gatewayCertPath + ";", "ssl_certificate_key " + gatewayKeyPath + ";", "ssl_protocols TLSv1.2 TLSv1.3;"} {
		if !strings.Contains(srv, want) {
			t.Errorf("server lacks %q", want)
		}
	}
	if strings.Contains(srv, "listen 3100;") {
		t.Error("the gateway must not listen in the clear")
	}
}

// TestConnectGatewayKeepsTheCredential: in connect mode the connected Loki's credential appears
// only where the gateway forwards a push upstream, never as something a client can read; the
// gateway serves no read path, verifies the upstream certificate, and in single-tenant mode
// sends no tenant.
func TestConnectGatewayKeepsTheCredential(t *testing.T) {
	conf := renderConnect(t, false)
	push := block(t, conf, "location = /loki/api/v1/push")
	if strings.Count(conf, connectCred) != 1 || !strings.Contains(push, `proxy_set_header Authorization "`+connectCred+`";`) {
		t.Fatalf("the credential must appear exactly once, in the push upstream headers:\n%s", conf)
	}
	for _, want := range []string{"proxy_ssl_verify on;", "proxy_ssl_server_name on;", "proxy_ssl_trusted_certificate " + systemCABundle + ";",
		"proxy_pass https://loki.example.com:443;", "proxy_set_header X-Scope-OrgID $loki_push_tenant;"} {
		if !strings.Contains(push, want) {
			t.Errorf("push location lacks %q", want)
		}
	}
	if strings.Contains(conf, "query_range") || strings.Contains(conf, "$loki_reader") {
		t.Error("a connect-mode gateway must not serve reads")
	}
	single := block(t, renderConnect(t, true), "location = /loki/api/v1/push")
	if !strings.Contains(single, `proxy_set_header X-Scope-OrgID "";`) {
		t.Errorf("single tenant mode must clear the tenant header:\n%s", single)
	}
	for _, bad := range []gatewayConfig{
		{Push: map[string]string{}, Upstream: "https://loki.example.com", UpstreamAuth: `Bearer x"; return 200; #`},
		{Push: map[string]string{}, Upstream: "https://loki.example.com/prefix"},
		{Push: map[string]string{}, Upstream: "https://u:p@loki.example.com"},
		{Push: map[string]string{}, Upstream: `https://loki;evil`},
	} {
		if _, err := renderGateway(bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%+v: want refused, got %v", bad, err)
		}
	}
}

// TestGatewayMapsEachPushTokenToItsOwnTenant: a push token yields exactly its environment's
// tenant, the read token yields none, and the map defaults to empty.
func TestGatewayMapsEachPushTokenToItsOwnTenant(t *testing.T) {
	m := block(t, render(t), "map $http_authorization $loki_push_tenant")
	for token, tenant := range map[string]string{pushTokA: "enva", pushTokB: "envb"} {
		if !strings.Contains(m, `"Bearer `+token+`" "`+tenant+`";`) {
			t.Errorf("push token for %s is not mapped to it:\n%s", tenant, m)
		}
	}
	if strings.Contains(m, readTok) {
		t.Error("the read token must not map to a push tenant")
	}
	if !strings.Contains(m, `default "";`) {
		t.Error("an unknown token must map to no tenant")
	}
	if got := strings.Count(m, `"Bearer `); got != 2 {
		t.Errorf("want exactly two push entries, got %d", got)
	}
	r := block(t, render(t), "map $http_authorization $loki_reader")
	if !strings.Contains(r, `"Bearer `+readTok+`" 1;`) || strings.Contains(r, pushTokA) || strings.Contains(r, pushTokB) {
		t.Errorf("only the read token may read:\n%s", r)
	}
}

// TestGatewayPushIsPostOnlyAndSetsTheTenant: the push location refuses other methods, refuses
// an unknown token, overwrites any client X-Scope-OrgID with the token's tenant and strips auth.
func TestGatewayPushIsPostOnlyAndSetsTheTenant(t *testing.T) {
	loc := block(t, render(t), "location = /loki/api/v1/push")
	for _, want := range []string{
		"limit_except POST {\n                deny all;",
		"if ($loki_push_tenant = \"\") {\n                return 401;",
		"proxy_set_header X-Scope-OrgID $loki_push_tenant;",
		"proxy_set_header Authorization \"\";",
		"proxy_pass " + lokiUpstream + ";",
	} {
		if !strings.Contains(loc, want) {
			t.Errorf("push location lacks %q:\n%s", want, loc)
		}
	}
	if strings.Contains(loc, "$http_x_scope_orgid") || strings.Contains(loc, "$loki_reader") {
		t.Errorf("the push location must not take a tenant from the client or accept the read token:\n%s", loc)
	}
}

// TestGatewayReadIsGetOnlyAndReadTokenOnly: the read paths need the read token, take one
// well-formed tenant, and the push path is not among them.
func TestGatewayReadIsGetOnlyAndReadTokenOnly(t *testing.T) {
	conf := render(t)
	loc := block(t, conf, "location ~ ^/loki/api/v1/(")
	for _, want := range []string{
		"limit_except GET {",
		"if ($loki_reader = 0) {\n                return 401;",
		"if ($loki_read_tenant = \"\") {\n                return 400;",
		"proxy_set_header X-Scope-OrgID $loki_read_tenant;",
		"proxy_set_header Authorization \"\";",
	} {
		if !strings.Contains(loc, want) {
			t.Errorf("read location lacks %q:\n%s", want, loc)
		}
	}
	header := loc[:strings.Index(loc, "{")]
	re := regexp.MustCompile(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(header), "location ~")))
	for path, want := range map[string]bool{
		"/loki/api/v1/query_range": true, "/loki/api/v1/labels": true, "/loki/api/v1/label/pod/values": true,
		"/loki/api/v1/push": false, "/loki/api/v1/delete": false, "/config": false, "/loki/api/v1/label/../values": false,
	} {
		if got := re.MatchString(path); got != want {
			t.Errorf("read location matches %s = %v, want %v", path, got, want)
		}
	}
	tenant := block(t, conf, "map $http_x_scope_orgid $loki_read_tenant")
	tm := regexp.MustCompile(`"~(\^[^"]+)"`).FindStringSubmatch(tenant)
	if tm == nil {
		t.Fatalf("no tenant pattern in %s", tenant)
	}
	tenantRe := regexp.MustCompile(tm[1])
	for v, want := range map[string]bool{"enva": true, "d4kq2b0p6vtd8tsl2d4g": true, "enva|envb": false, "": false, "ENVA": false, "a b": false} {
		if got := tenantRe.MatchString(v); got != want {
			t.Errorf("tenant %q accepted = %v, want %v", v, got, want)
		}
	}
	if !strings.Contains(block(t, conf, "location / {"), "return 404;") {
		t.Error("every other path must be refused")
	}
}

// TestGatewayRefusesValuesThatWouldChangeTheConfig: a token or tenant carrying a quote, space
// or semicolon is refused before rendering, as is a push token equal to the read token.
func TestGatewayRefusesValuesThatWouldChangeTheConfig(t *testing.T) {
	bad := []gatewayConfig{
		{ReadToken: `short`, Upstream: lokiUpstream},
		{ReadToken: readTok, Upstream: lokiUpstream, Push: map[string]string{`x"; deny all; #aaaaaaaaaaaaaaaaaaaaaaaaaaaaa`: "enva"}},
		{ReadToken: readTok, Upstream: lokiUpstream, Push: map[string]string{pushTokA: `enva" "envb`}},
		{ReadToken: readTok, Upstream: lokiUpstream, Push: map[string]string{readTok: "enva"}},
	}
	for i, c := range bad {
		if _, err := renderGateway(c); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("case %d: want refused, got %v", i, err)
		}
	}
}

// TestGatewayIsDeterministic: the same tokens render the same file, so a rewrite is a no-op diff.
func TestGatewayIsDeterministic(t *testing.T) {
	first, second := render(t), render(t)
	if first != second {
		t.Fatal("the gateway config depends on map order")
	}
	braces := strings.Count(first, "{") - strings.Count(first, "}")
	if braces != 0 {
		t.Fatalf("unbalanced braces: %d", braces)
	}
}
