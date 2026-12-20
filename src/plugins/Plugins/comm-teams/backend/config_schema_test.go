// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"strings"
	"testing"
)

// TestWebhookURLIsDeclaredSecret: the URL is the credential, so the host must redact it and
// offer its vault link control; both read the schema's secret marking.
func TestWebhookURLIsDeclaredSecret(t *testing.T) {
	for _, field := range teamsConfigSchema() {
		if field.Key == "webhook_url" {
			if field.Type != "secret" && !field.Secret {
				t.Fatalf("webhook_url is declared %q, not secret", field.Type)
			}
			return
		}
	}
	t.Fatal("webhook_url is missing from the schema")
}

// TestManifestVersionMatchesSymbol: the loader refuses a .so whose Version differs from plugin.yaml.
func TestManifestVersionMatchesSymbol(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := `version:  "` + Plugin.(*CommTeamsPlugin).manifest.Version + `"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("plugin.yaml does not carry %s", want)
	}
}
