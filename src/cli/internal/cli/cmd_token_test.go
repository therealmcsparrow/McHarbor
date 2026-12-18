// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestTokenExchangePrintsOnlyTheShortLivedKey guards the CI contract: stdout carries the new
// key and nothing else, so `export MCHARBOR_API_KEY=$(mcharbor token exchange)` works, and
// the request names the lifetime and narrowing flags exactly as given.
func TestTokenExchangePrintsOnlyTheShortLivedKey(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/api-keys/exchange": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"id": "child1", "key": "mch_shortlived", "expiresAt": "2026-12-18T10:15:00Z"})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "token", "exchange", "--ttl", "30m",
		"--scope", "stacks.manage", "--allow-cidr", "10.1.0.0/16", "--env-scope", "env-a")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout != "mch_shortlived\n" {
		t.Fatalf("stdout = %q, want only the key", stdout)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/api-keys/exchange"]), &body); err != nil {
		t.Fatalf("request body: %v", err)
	}
	if body["ttlMinutes"] != float64(30) {
		t.Errorf("ttlMinutes = %v, want 30", body["ttlMinutes"])
	}
	for field, want := range map[string]string{"scopes": "stacks.manage", "allowedCidrs": "10.1.0.0/16", "environmentIds": "env-a"} {
		list, _ := body[field].([]any)
		if len(list) != 1 || list[0] != want {
			t.Errorf("%s = %v, want [%s]", field, body[field], want)
		}
	}
	if _, sent := body["roleIds"]; sent {
		t.Errorf("roleIds sent without --role; an omitted list must inherit: %v", body)
	}
}

// TestTokenExchangeRefusesABadTTLBeforeCallingTheServer keeps the 1-60 minute rule local too.
func TestTokenExchangeRefusesABadTTLBeforeCallingTheServer(t *testing.T) {
	f := groupServer(t, nil)
	for _, ttl := range []string{"61m", "30s", "0m", "90s", "2h"} {
		code, _, stderr := run(t, f, goodKey, "token", "exchange", "--ttl", ttl)
		if code != ExitUsage || !strings.Contains(stderr, "--ttl") {
			t.Errorf("--ttl %s: exit %d, stderr %q; want a usage error naming --ttl", ttl, code, stderr)
		}
	}
	if len(f.requests) != 0 {
		t.Fatalf("%d requests sent for refused TTLs", len(f.requests))
	}
}

// TestAllowCIDRWarnsOnAnyAddress: 0.0.0.0/0 or ::/0 is accepted but lifts the restriction,
// so each command that takes --allow-cidr says so on stderr and still does what was asked.
func TestAllowCIDRWarnsOnAnyAddress(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/api-keys":          func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "k1", "key": "mch_new"}) },
		"PATCH /api/api-keys/k1":      func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "k1"}) },
		"POST /api/api-keys/exchange": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "c1", "key": "mch_child"}) },
	})
	for _, args := range [][]string{
		{"api-key", "create", "ci", "--scope", "stacks.view", "--allow-cidr", "0.0.0.0/0"},
		{"api-key", "update", "k1", "--allow-cidr", "10.0.0.0/8", "--allow-cidr", "::/0"},
		{"token", "exchange", "--allow-cidr", "0.0.0.0/0"},
	} {
		code, _, stderr := run(t, f, goodKey, args...)
		if code != 0 || !strings.Contains(stderr, "matches every address") {
			t.Errorf("%v: exit %d, stderr %q; want success with the any-address warning", args, code, stderr)
		}
	}
	if _, _, stderr := run(t, f, goodKey, "api-key", "update", "k1", "--allow-cidr", "10.0.0.0/8"); strings.Contains(stderr, "matches every address") {
		t.Errorf("a narrow list must not warn: %q", stderr)
	}
}

// TestAPIKeyCreateAndUpdateSendTheAllowList guards --allow-cidr on both commands and the
// explicit clear, which must send an empty list rather than omit the field.
func TestAPIKeyCreateAndUpdateSendTheAllowList(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/api-keys":     func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "k1", "key": "mch_new"}) },
		"PATCH /api/api-keys/k1": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "k1"}) },
	})
	if code, _, stderr := run(t, f, goodKey, "api-key", "create", "ci", "--scope", "stacks.view",
		"--allow-cidr", "203.0.113.0/24", "--allow-cidr", "2001:db8::1"); code != 0 {
		t.Fatalf("create: exit %d, %q", code, stderr)
	}
	if got := f.bodies["POST /api/api-keys"]; !strings.Contains(got, `"allowedCidrs":["203.0.113.0/24","2001:db8::1"]`) {
		t.Fatalf("create body %s lacks the allow-list", got)
	}

	if code, _, stderr := run(t, f, goodKey, "api-key", "update", "k1", "--allow-cidr", "10.0.0.0/8"); code != 0 {
		t.Fatalf("update: exit %d, %q", code, stderr)
	}
	if got := f.bodies["PATCH /api/api-keys/k1"]; !strings.Contains(got, `"allowedCidrs":["10.0.0.0/8"]`) || strings.Contains(got, `"scopes"`) {
		t.Fatalf("update body %s: want only the allow-list", got)
	}

	if code, _, stderr := run(t, f, goodKey, "api-key", "update", "k1", "--clear-allow-cidrs"); code != 0 {
		t.Fatalf("clear: exit %d, %q", code, stderr)
	}
	if got := f.bodies["PATCH /api/api-keys/k1"]; !strings.Contains(got, `"allowedCidrs":[]`) {
		t.Fatalf("clear body %s: want an explicit empty list", got)
	}

	code, _, _ := run(t, f, goodKey, "api-key", "update", "k1")
	if code != ExitUsage {
		t.Fatalf("update with nothing to change: exit %d, want a usage error", code)
	}
}
