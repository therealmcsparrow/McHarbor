// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/keymaterial"
)

// TestGeneratedSecretIsNotWarnedAbout: startup exports the data-directory secret as
// MCHARBOR_SECRET for config.Load, which must not read as the operator using the variable.
func TestGeneratedSecretIsNotWarnedAbout(t *testing.T) {
	cfg := &config.Config{
		SecretOrigin: keymaterial.Origin{Kind: keymaterial.KindEnv, Var: secretEnv},
		Deprecations: []keymaterial.Deprecation{{Var: secretEnv, Use: "/run/secrets/mcharbor_secret"}, {Var: "ENCRYPTION_KEY", Use: "/run/secrets/mcharbor_master_key"}},
	}
	adoptGeneratedSecret(cfg)
	if cfg.SecretOrigin.Kind != keymaterial.KindNone {
		t.Errorf("a generated secret must have no operator origin, got %+v", cfg.SecretOrigin)
	}
	if len(cfg.Deprecations) != 1 || cfg.Deprecations[0].Var != "ENCRYPTION_KEY" {
		t.Errorf("only the generated secret's warning may go, got %+v", cfg.Deprecations)
	}
}

// TestSecretDeprecationsAreLoggedAsWarnings is the boot-time warning itself: one WARN line per
// variable, naming the variable and the secret file, never the value.
func TestSecretDeprecationsAreLoggedAsWarnings(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	cfg := &config.Config{EncryptionKey: "the-key-value", Deprecations: []keymaterial.Deprecation{{Var: "ENCRYPTION_KEY", Use: "/run/secrets/mcharbor_master_key"}}}
	logSecretDeprecations(logger, cfg)
	out := buf.String()
	if strings.Count(out, "level=WARN") != 1 || !strings.Contains(out, "variable=ENCRYPTION_KEY") || !strings.Contains(out, "/run/secrets/mcharbor_master_key") {
		t.Fatalf("want one WARN naming ENCRYPTION_KEY and its secret file, got %q", out)
	}
	if strings.Contains(out, "the-key-value") {
		t.Fatalf("the warning must not carry the key: %q", out)
	}
}
