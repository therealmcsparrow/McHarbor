// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckDestination_RefusesMetadataAndEmbeddedForms(t *testing.T) {
	refused := []string{
		"169.254.169.254:80",
		"100.100.100.200:80",
		"[fd00:ec2::254]:80",
		"255.255.255.255:80",
		"0.1.2.3:80",
		"224.0.0.1:80",
		"[fe80::1%eth0]:443",
		"[::ffff:169.254.169.254]:80",
		"[64:ff9b::a9fe:a9fe]:80",
		"[64:ff9b:1::a9fe:a9fe]:80",
		"[2002:a9fe:a9fe::1]:80",
		"[::a9fe:a9fe]:80",
		"[2001:0:a9fe:a9fe::1]:80",
		"[2001:db8::5efe:a9fe:a9fe]:80",
	}
	for _, addr := range refused {
		if err := checkDestination(addr); !errors.Is(err, errDestinationRefused) {
			t.Errorf("checkDestination(%q) = %v, want errDestinationRefused", addr, err)
		}
	}
	allowed := []string{"127.0.0.1:8080", "[::1]:8080", "10.1.2.3:443", "192.168.1.10:80", "172.16.0.5:80", "[fd12:3456::1]:443", "[64:ff9b::808:808]:443"}
	for _, addr := range allowed {
		if err := checkDestination(addr); err != nil {
			t.Errorf("checkDestination(%q) = %v, want nil", addr, err)
		}
	}
}

func TestGuardedTransport_RefusesMetadataAndFollowsRedirectsThroughGuard(t *testing.T) {
	client := &http.Client{Transport: guardedTransport()}
	if _, err := client.Get("http://169.254.169.254/latest/meta-data/"); !errors.Is(err, errDestinationRefused) {
		t.Fatalf("metadata GET = %v, want errDestinationRefused", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://[64:ff9b::a9fe:a9fe]/latest/meta-data/", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	if _, err := client.Get(srv.URL); !errors.Is(err, errDestinationRefused) {
		t.Fatalf("redirect to metadata = %v, want errDestinationRefused", err)
	}
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer ok.Close()
	resp, err := client.Get(ok.URL)
	if err != nil {
		t.Fatalf("loopback GET refused: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
}
