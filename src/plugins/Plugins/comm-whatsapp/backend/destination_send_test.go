// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func TestSendBotRefusesMetadataBaseURL(t *testing.T) {
	cfg := map[string]string{"business_api_url": "http://169.254.169.254", "api_key": "k", "recipient_phone": "+31600000000"}
	err := sendBot(context.Background(), cfg, plugin.NotificationMessage{Title: "t", Message: "m"})
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("sendBot to the metadata address = %v, want errDestinationRefused", err)
	}
}
