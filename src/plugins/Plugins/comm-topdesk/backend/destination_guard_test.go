// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/http"
	"testing"
)

func TestCheckDestinationRefusesMetadataAndEmbeddedForms(t *testing.T) {
	for _, addr := range []string{
		"169.254.169.254:443", "100.100.100.200:443", "[fd00:ec2::254]:443", "0.1.2.3:443", "224.0.0.1:443",
		"[fe80::1]:443", "[::ffff:169.254.169.254]:443", "[64:ff9b::a9fe:a9fe]:443", "[2002:a9fe:a9fe::1]:443",
		"[2001::5601:5601]:443",
	} {
		if err := checkDestination(addr); !errors.Is(err, errDestinationRefused) {
			t.Errorf("%s: %v", addr, err)
		}
	}
	for _, addr := range []string{"127.0.0.1:8443", "10.1.2.3:443", "[::1]:443", "[64:ff9b::808:808]:443"} {
		if err := checkDestination(addr); err != nil {
			t.Errorf("%s refused: %v", addr, err)
		}
	}
}

func TestDefaultClientRefusesMetadataInstance(t *testing.T) {
	_, err := (&http.Client{Transport: guardedTransport()}).Get("http://169.254.169.254/latest/meta-data/")
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("got %v", err)
	}
}
