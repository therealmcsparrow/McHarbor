// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

const testHash = "$2a$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"

func sampleRoutes() []Route {
	return []Route{
		{ID: "r1", Host: "app.example.com", Target: "web", Port: 8080, RedirectHTTPS: true},
		{ID: "r2", Host: "app.example.com", PathPrefix: "/api", Target: "api", Port: 3000, RedirectHTTPS: true, StripPrefix: true},
		{ID: "r3", Host: "admin.example.com", Target: "panel", Port: 80, RedirectHTTPS: false,
			AuthUser: "ops", AuthHash: testHash, AllowIPs: []string{"10.0.0.0/8", "192.168.1.5"}},
	}
}

func TestRenderEveryRouteAppearsExactlyOnce(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for round := 0; round < 50; round++ {
		n := 1 + rng.Intn(12)
		routes := make([]Route, 0, n)
		for i := 0; i < n; i++ {
			routes = append(routes, Route{
				ID: fmt.Sprintf("id%d", i), Host: fmt.Sprintf("h%d.example.com", rng.Intn(5)),
				PathPrefix: []string{"", "/a", "/b/c"}[i%3], Target: fmt.Sprintf("c%d", i), Port: 1 + rng.Intn(65535),
				RedirectHTTPS: rng.Intn(2) == 0,
			})
		}
		seen := map[string]bool{}
		unique := routes[:0]
		for _, r := range routes {
			k := r.Host + "|" + r.PathPrefix
			if !seen[k] {
				seen[k] = true
				unique = append(unique, r)
			}
		}
		out, err := RenderCaddyfile("", unique)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		for _, r := range unique {
			if c := strings.Count(out, "# route "+r.ID+"\n"); c != 1 {
				t.Fatalf("route %s appears %d times in:\n%s", r.ID, c, out)
			}
			if c := strings.Count(out, fmt.Sprintf("reverse_proxy %s:%d\n", r.Target, r.Port)); c != 1 {
				t.Fatalf("upstream of %s appears %d times", r.ID, c)
			}
		}
	}
}

func TestRenderRedirectAuthAndAllowList(t *testing.T) {
	out, err := RenderCaddyfile("ops@example.com", sampleRoutes())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"email ops@example.com",
		"app.example.com {\n",
		"http://admin.example.com, https://admin.example.com {\n",
		"handle_path /api* {",
		"@denied not remote_ip 10.0.0.0/8 192.168.1.5\n",
		"respond @denied 403",
		"basic_auth {\n\t\t\tops " + testHash,
		"reverse_proxy web:8080",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Index(out, "# route r2") > strings.Index(out, "# route r1") {
		t.Errorf("longer prefix must precede the catch-all:\n%s", out)
	}
	again, _ := RenderCaddyfile("ops@example.com", sampleRoutes())
	if again != out {
		t.Error("rendering is not deterministic")
	}
}

func TestRenderRejectsHostileInput(t *testing.T) {
	cases := map[string]Route{
		"newline host":   {ID: "x", Host: "a.example.com\n}\nevil.com {", Target: "web", Port: 80},
		"brace host":     {ID: "x", Host: "a.example.com{", Target: "web", Port: 80},
		"wildcard host":  {ID: "x", Host: "*.example.com", Target: "web", Port: 80},
		"ip host":        {ID: "x", Host: "10.0.0.1", Target: "web", Port: 80},
		"upper host":     {ID: "x", Host: "App.example.com", Target: "web", Port: 80},
		"host with port": {ID: "x", Host: "a.example.com:8080", Target: "web", Port: 80},
		"path traversal": {ID: "x", Host: "a.example.com", PathPrefix: "/a/../b", Target: "web", Port: 80},
		"path brace":     {ID: "x", Host: "a.example.com", PathPrefix: "/a{b}", Target: "web", Port: 80},
		"target space":   {ID: "x", Host: "a.example.com", Target: "web 1", Port: 80},
		"target colon":   {ID: "x", Host: "a.example.com", Target: "web:80", Port: 80},
		"port zero":      {ID: "x", Host: "a.example.com", Target: "web", Port: 0},
		"bad ip":         {ID: "x", Host: "a.example.com", Target: "web", Port: 80, AllowIPs: []string{"10.0.0.0/8; evil"}},
		"bad hash":       {ID: "x", Host: "a.example.com", Target: "web", Port: 80, AuthUser: "u", AuthHash: "plain"},
		"bad user":       {ID: "x", Host: "a.example.com", Target: "web", Port: 80, AuthUser: "u v", AuthHash: testHash},
	}
	for name, r := range cases {
		if _, err := RenderCaddyfile("", []Route{r}); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
	if _, err := RenderCaddyfile("a@b.c\n}\nx", nil); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("hostile email accepted: %v", err)
	}
}

func TestRenderEmptyIsValidGlobalBlock(t *testing.T) {
	out, err := RenderCaddyfile("", nil)
	if err != nil || out != "{\n}\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}
