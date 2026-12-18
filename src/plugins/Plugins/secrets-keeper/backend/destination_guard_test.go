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
	for _, addr := range []string{"127.0.0.1:8080", "10.1.2.3:443", "[fd12:3456::1]:443"} {
		if err := checkDestination(addr); err != nil {
			t.Errorf("checkDestination(%q) = %v, want allowed", addr, err)
		}
	}
}

func TestTheSDKTransportDialsThroughTheGuard(t *testing.T) {
	client := &http.Client{Transport: sdkTransport()}
	for _, target := range []string{"http://169.254.169.254/api/rest/sm/v1/get_secret", "http://127.0.0.1:9/api/rest/sm/v1/get_secret"} {
		resp, err := client.Get(target)
		if err == nil {
			if cerr := resp.Body.Close(); cerr != nil {
				t.Error(cerr)
			}
		}
		if !errors.Is(err, errDestinationRefused) {
			t.Fatalf("%s = %v, want refused", target, err)
		}
	}
}
