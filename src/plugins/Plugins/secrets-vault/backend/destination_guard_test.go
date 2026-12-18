// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"testing"
)

func TestCheckDestinationRefusesMetadata(t *testing.T) {
	for _, addr := range []string{"169.254.169.254:80", "[fd00:ec2::254]:80", "[64:ff9b::a9fe:a9fe]:80", "0.1.2.3:80"} {
		if err := checkDestination(addr); !errors.Is(err, errDestinationRefused) {
			t.Errorf("checkDestination(%q) = %v, want refused", addr, err)
		}
	}
	for _, addr := range []string{"127.0.0.1:8200", "10.1.2.3:8200", "[fd12:3456::1]:8200"} {
		if err := checkDestination(addr); err != nil {
			t.Errorf("checkDestination(%q) = %v, want allowed", addr, err)
		}
	}
}

// TestLoopbackAndPlainHTTPNeedOptIns: without the opt-ins an http address is refused before any
// dial, and the host itself is refused at the dial.
func TestLoopbackAndPlainHTTPNeedOptIns(t *testing.T) {
	srv := fakeVault(t)
	res := call(t, "/api/secrets-vault/test", request{Config: map[string]string{"address": srv.URL}, Credentials: rootToken})
	if res.status != http.StatusBadRequest || res.body["code"] != "secrets_vault.insecure_http_refused" {
		t.Fatalf("plain http without opt-in: %d %s", res.status, res.raw)
	}
	res = call(t, "/api/secrets-vault/test", request{Config: map[string]string{"address": srv.URL, "allow_insecure_http": "true"}, Credentials: rootToken})
	if res.status != http.StatusBadGateway {
		t.Fatalf("loopback without opt-in: %d %s", res.status, res.raw)
	}
}

func TestTheVaultClientDialsThroughTheGuard(t *testing.T) {
	c := newVaultClient()
	req, err := http.NewRequest(http.MethodGet, "http://169.254.169.254/v1/sys/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err == nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Error(cerr)
		}
	}
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("metadata dial = %v, want refused", err)
	}
}
