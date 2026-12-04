// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func manifestText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestManifestAgreesWithTheCompiledSymbol(t *testing.T) {
	text := manifestText(t)
	m := Plugin.Manifest()
	for _, want := range []string{
		"slug:     \"" + m.Slug + "\"",
		"version:  \"" + m.Version + "\"",
		"key:      \"jira_service_management\"",
		"name:     \"" + m.Name + "\"",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("plugin.yaml lacks %s", want)
		}
	}
	if channelType != "jira_service_management" {
		t.Fatal(channelType)
	}
}

func TestChannelPermissionKeyMatchesTheCatalogGrammar(t *testing.T) {
	text := manifestText(t)
	m := regexp.MustCompile(`key:\s+"(channels\.[^"]+)"`).FindStringSubmatch(text)
	if m == nil {
		t.Fatal("no channels.* permission declared")
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9_.]{0,62}[a-z0-9]$`).MatchString(m[1]) || m[1] != "channels.use_comm_jira_service_management" {
		t.Fatalf("key %q", m[1])
	}
	if !strings.Contains(text, "- notification.adapter.register") || !strings.Contains(text, "- encryption.handle.read") {
		t.Fatal("scope tokens missing")
	}
}

func TestConfigSchemaMarksCredentialsSecret(t *testing.T) {
	for _, f := range configSchema() {
		if f.Key == "api_token" && (!f.Secret || f.Type != "secret") {
			t.Fatal("api_token must be a secret field")
		}
		if f.LabelKey == "" {
			t.Errorf("%s has no label key", f.Key)
		}
	}
}
