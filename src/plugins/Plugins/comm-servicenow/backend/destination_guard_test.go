// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

func TestCheckDestination(t *testing.T) {
	refused := []string{
		"169.254.169.254:443", "100.100.100.200:443", "0.0.0.0:443", "224.0.0.1:443", "255.255.255.255:443",
		"[fe80::1]:443", "[::]:443", "[ff02::1]:443", "[fd00:ec2::254]:443", "[::ffff:169.254.169.254]:443",
		"[64:ff9b::a9fe:a9fe]:443", "[2002:a9fe:a9fe::1]:443", "not-an-address",
	}
	for _, a := range refused {
		if err := checkDestination(a); !errors.Is(err, errDestinationRefused) {
			t.Errorf("%s must be refused, got %v", a, err)
		}
	}
	for _, a := range []string{"203.0.113.10:443", "10.1.2.3:443", "127.0.0.1:443", "[2001:db8::1]:443"} {
		if err := checkDestination(a); err != nil {
			t.Errorf("%s must be allowed, got %v", a, err)
		}
	}
}

func TestDefaultClientRefusesMetadataAddress(t *testing.T) {
	c := NewClient(nil)
	cfg := cfgMust(t, with(map[string]string{"instance_url": "https://169.254.169.254"}))
	err := c.doJSON(context.Background(), cfg, http.MethodGet, "/api/now/table/incident", nil, nil)
	if err == nil || !errors.Is(err, incident.ErrOperatorMessage) || errors.Is(err, incident.ErrRetryable) {
		t.Fatalf("a refused destination is a permanent operator error, got %v", err)
	}
}
