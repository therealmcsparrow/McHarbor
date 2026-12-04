// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"strings"
	"testing"
)

func TestTestRefusesMetadataInstanceURL(t *testing.T) {
	_, cfg, _ := fakeITop(t, func(restCall) string { return `{"code":0,"objects":{}}` })
	cfg["instance_url"] = "https://169.254.169.254"
	err := NewClient(nil).Test(context.Background(), cfg)
	if err == nil || !strings.Contains(err.Error(), "not an allowed destination") {
		t.Fatalf("Test against the metadata address = %v, want a destination refusal", err)
	}
}
