// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"testing"
)

func TestServiceLinksListTheEnvironmentsHostnames(t *testing.T) {
	g := newRig(t)
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/hostnames?env=e1", hostnameBody("status.example.com"), true)
	g.call("POST", "/controller?env=e2", map[string]string{}, true)
	g.call("POST", "/hostnames?env=e2", hostnameBody("other.example.com"), true)

	code, out, raw := g.call("GET", "/links?env=e1", nil, true)
	rows, _ := out["data"].([]any)
	if code != http.StatusOK || len(rows) != 1 {
		t.Fatalf("links: %d %s", code, raw)
	}
	row := rows[0].(map[string]any)
	if row["url"] != "https://status.example.com" || row["name"] != "status.example.com" || row["environmentId"] != "e1" {
		t.Fatalf("row: %v", row)
	}
}

func TestServiceLinksRefuseAnonymousAndEnvlessCalls(t *testing.T) {
	g := newRig(t)
	if code, _, _ := g.call("GET", "/links?env=e1", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", code)
	}
	if code, _, _ := g.call("GET", "/links", nil, true); code != http.StatusBadRequest {
		t.Fatalf("no environment: %d", code)
	}
}

func TestServiceLinksJoinTheirContainerByName(t *testing.T) {
	g := newRig(t)
	g.eng.ids = map[string]string{"mcharbor": "abc123", "other": "zzz"}
	g.call("POST", "/controller?env=e1", map[string]string{}, true)
	g.call("POST", "/hostnames?env=e1", hostnameBody("status.example.com"), true)

	_, out, raw := g.call("GET", "/links?env=e1", nil, true)
	rows, _ := out["data"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["containerId"] != "abc123" {
		t.Fatalf("link should carry the id of container mcharbor: %s", raw)
	}

	g.eng.ids = map[string]string{"other": "zzz"}
	_, out, raw = g.call("GET", "/links?env=e1", nil, true)
	rows, _ = out["data"].([]any)
	if _, set := rows[0].(map[string]any)["containerId"]; set || len(rows) != 1 {
		t.Fatalf("an unknown target must stay ungrouped: %s", raw)
	}

	g.eng.idsErr = errors.New("docker down")
	code, out, raw := g.call("GET", "/links?env=e1", nil, true)
	rows, _ = out["data"].([]any)
	if code != http.StatusOK || len(rows) != 1 {
		t.Fatalf("a Docker failure must not hide the links: %d %s", code, raw)
	}
}
