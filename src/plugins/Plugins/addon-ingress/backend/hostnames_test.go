// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"testing"
)

func hostnameBody(host string) map[string]any {
	return map[string]any{"hostname": host, "upstream": map[string]any{"target": "mcharbor", "port": 8705}}
}

func TestHostnameLifecycle(t *testing.T) {
	g := newRig(t)
	if code, out, _ := g.call("POST", "/hostnames?env=e1", hostnameBody("status.example.com"), true); code != http.StatusConflict || out["code"] != "ingress.not_installed" {
		t.Fatalf("without a controller: %d %v", code, out)
	}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)

	code, out, raw := g.call("POST", "/hostnames?env=e1", hostnameBody("Status.Example.com"), true)
	if code != http.StatusOK || out["data"].(map[string]any)["status"] != "pending" {
		t.Fatalf("request: %d %s", code, raw)
	}
	if code, _, _ := g.call("POST", "/hostnames?env=e1", hostnameBody("status.example.com"), true); code != http.StatusOK {
		t.Fatalf("a repeated request is the same request: %d", code)
	}
	other := map[string]any{"hostname": "status.example.com", "upstream": map[string]any{"target": "elsewhere", "port": 80}}
	if code, out, _ := g.call("POST", "/hostnames?env=e1", other, true); code != http.StatusConflict || out["code"] != "ingress.route_exists" {
		t.Fatalf("a route pointing elsewhere must not be overwritten: %d %v", code, out)
	}
	if code, out, _ := g.call("GET", "/hostnames?env=e1&hostname=status.example.com", nil, true); code != http.StatusOK || out["data"].(map[string]any)["hostname"] != "status.example.com" {
		t.Fatalf("status: %d %v", code, out)
	}
	if code, _, _ := g.call("DELETE", "/hostnames?env=e1&hostname=status.example.com", nil, true); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	if code, _, _ := g.call("GET", "/hostnames?env=e1&hostname=status.example.com", nil, true); code != http.StatusNotFound {
		t.Fatalf("a released hostname has no route: %d", code)
	}
	if code, _, _ := g.call("DELETE", "/hostnames?env=e1&hostname=status.example.com", nil, true); code != http.StatusOK {
		t.Fatalf("releasing twice is not an error: %d", code)
	}
}

func TestHostnameRefusesBadInputAndSparesHandMadeRoutes(t *testing.T) {
	g := newRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	for _, host := range []string{"localhost", "10.0.0.1", "*.example.com", "a b.example.com"} {
		if code, out, _ := g.call("POST", "/hostnames?env=e1", hostnameBody(host), true); code != http.StatusBadRequest || out["code"] != "ingress.invalid_host" {
			t.Fatalf("%q: %d %v", host, code, out)
		}
	}
	manual := map[string]any{"host": "guarded.example.com", "target": "web", "port": 80, "authUser": "ops", "password": "correct horse"}
	if code, _, raw := g.call("POST", "/routes?env=e1", manual, true); code != http.StatusCreated {
		t.Fatalf("seed: %d %s", code, raw)
	}
	if code, _, _ := g.call("DELETE", "/hostnames?env=e1&hostname=guarded.example.com", nil, true); code != http.StatusOK {
		t.Fatal("release must answer ok")
	}
	if _, out, _ := g.call("GET", "/routes?env=e1", nil, true); len(out["data"].([]any)) != 1 {
		t.Fatal("a route with basic-auth was made by hand and must survive a release")
	}
}

func TestReleaseOnlyRemovesRoutesTheProviderCreated(t *testing.T) {
	g := newRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	plain := map[string]any{"host": "plain.example.com", "target": "web", "port": 80}
	if code, _, raw := g.call("POST", "/routes?env=e1", plain, true); code != http.StatusCreated {
		t.Fatalf("seed: %d %s", code, raw)
	}
	if code, _, _ := g.call("DELETE", "/hostnames?env=e1&hostname=plain.example.com", nil, true); code != http.StatusOK {
		t.Fatal("release must answer ok")
	}
	if _, out, _ := g.call("GET", "/routes?env=e1", nil, true); len(out["data"].([]any)) != 1 {
		t.Fatal("a hand-made plain route has no marker and must survive a release")
	}
	if code, _, _ := g.call("POST", "/hostnames?env=e1", hostnameBody("made.example.com"), true); code != http.StatusOK {
		t.Fatal("request failed")
	}
	if code, _, _ := g.call("DELETE", "/hostnames?env=e1&hostname=made.example.com", nil, true); code != http.StatusOK {
		t.Fatal("release failed")
	}
	if _, out, _ := g.call("GET", "/routes?env=e1", nil, true); len(out["data"].([]any)) != 1 {
		t.Fatal("the provider's own route must be removed by its release")
	}
}
