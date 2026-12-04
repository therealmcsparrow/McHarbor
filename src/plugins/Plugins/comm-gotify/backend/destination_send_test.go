// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func TestSendRefusesMetadataServerURL(t *testing.T) {
	cfg := map[string]string{"server_url": "http://169.254.169.254", "token": "t"}
	err := NewGotifyClient().Send(context.Background(), cfg, plugin.NotificationMessage{Title: "t", Message: "m"})
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("Send to the metadata address = %v, want errDestinationRefused", err)
	}
}
