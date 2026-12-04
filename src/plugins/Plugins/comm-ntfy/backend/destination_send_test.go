// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"
)

func TestTestRefusesMetadataServerURL(t *testing.T) {
	cfg := map[string]string{"server_url": "http://169.254.169.254", "topic": "alerts"}
	if err := NewNtfyClient().Test(context.Background(), cfg); !errors.Is(err, errDestinationRefused) {
		t.Fatalf("Test against the metadata address = %v, want errDestinationRefused", err)
	}
}
