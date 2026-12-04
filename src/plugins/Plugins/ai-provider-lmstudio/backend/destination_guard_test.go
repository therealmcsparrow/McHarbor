// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func TestCheckDestinationRefusesHostileAddresses(t *testing.T) {
	for _, addr := range []string{
		"169.254.169.254:25",
		"[fd00:ec2::254]:25",
		"100.100.100.200:25",
		"0.0.0.0:25",
		"[::]:25",
		"[fe80::1]:25",
		"[fe80::1%eth0]:25",
		"224.0.0.1:25",
		"[ff02::1]:25",
		"255.255.255.255:25",
		"[::ffff:169.254.169.254]:25",
		"[64:ff9b::a9fe:a9fe]:25",
		"[64:ff9b:1:a9fe:a9:fe00::]:25",
		"[2002:a9fe:a9fe::1]:25",
		"[2001:0:a9fe:a9fe::1]:25",
		"[2001:0:4136:e378:8000:63bf:5601:5601]:25",
		"[2001:db8::5efe:a9fe:a9fe]:25",
		"[::a9fe:a9fe]:25",
		"[::ffff:100.100.100.200]:25",
		"not-an-address",
		"relay.example.com:25",
	} {
		if err := checkDestination(addr); !errors.Is(err, errDestinationRefused) {
			t.Errorf("checkDestination(%q) = %v, want errDestinationRefused", addr, err)
		}
	}
}

func TestCheckDestinationAllowsLANLoopbackAndPublic(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1:25",
		"[::1]:25",
		"10.0.0.5:25",
		"172.16.4.2:25",
		"192.168.1.10:25",
		"[fd12:3456::1]:25",
		"[64:ff9b::a00:5]:25",
		"8.8.8.8:25",
		"[2606:4700::1111]:25",
	} {
		if err := checkDestination(addr); err != nil {
			t.Errorf("checkDestination(%q) = %v, want nil", addr, err)
		}
	}
}

func TestGuardedDialerRefusesUnixSockets(t *testing.T) {
	d := guardedDialer(time.Second)
	if err := d.Control("unix", "/var/run/docker.sock", nil); !errors.Is(err, errDestinationRefused) {
		t.Fatalf("unix control = %v, want errDestinationRefused", err)
	}
}

func TestGuardedTransportRefusesMetadataAndAllowsLoopback(t *testing.T) {
	client := &http.Client{Transport: newGuardedTransport(), Timeout: 3 * time.Second}
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://[64:ff9b::a9fe:a9fe]/",
		"http://[fd00:ec2::254]/",
	} {
		resp, err := client.Get(target)
		if err == nil {
			if cerr := resp.Body.Close(); cerr != nil {
				t.Logf("close body: %v", cerr)
			}
			t.Fatalf("GET %s succeeded, want errDestinationRefused", target)
		}
		if !errors.Is(err, errDestinationRefused) {
			t.Errorf("GET %s = %v, want errDestinationRefused", target, err)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, "ok"); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("loopback GET refused: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Logf("close body: %v", err)
	}
}

func TestGuardedTransportRefusesRedirectToMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	t.Cleanup(server.Close)
	client := &http.Client{Transport: newGuardedTransport(), Timeout: 3 * time.Second}
	resp, err := client.Get(server.URL)
	if err == nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Logf("close body: %v", cerr)
		}
		t.Fatal("redirect to the metadata service was followed")
	}
	if !errors.Is(err, errDestinationRefused) {
		t.Errorf("redirect = %v, want errDestinationRefused", err)
	}
}

func TestClientRefusesMetadataBaseURL(t *testing.T) {
	_, err := newLmstudioClient().Complete(context.Background(),
		map[string]string{"api_key": "k", "base_url": "http://169.254.169.254", "default_model": "m"},
		plugin.LLMRequest{Model: "m", Messages: []plugin.LLMMessage{{Role: "user", Content: "hi"}}})
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("Complete = %v, want errDestinationRefused", err)
	}
}
