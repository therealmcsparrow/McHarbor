// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/pluginruntime"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestBridgeHandsPluginResolvedConfigAndAuditsNoValue drives the bridge half of the plugin
// ChannelConfig handle: the vault value arrives in-process, and the audit row names the channel
// and the caller but carries no config key or value.
func TestBridgeHandsPluginResolvedConfigAndAuditsNoValue(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	bridge := &HostBridge{app: &router.AppDeps{AuditLog: audit.NewLogger(f.db, "test-hmac")}, service: f.svc}
	ctx := context.WithValue(f.ctx, auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})

	channelType, err := bridge.ChannelTypeOf(ctx, ch.ID)
	if err != nil || channelType != "mailer" {
		t.Fatalf("ChannelTypeOf = %q, %v", channelType, err)
	}
	cfg, err := bridge.DecryptedChannelConfig(ctx, "comm-mailer", ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["password"] != "vault-v1" || cfg["host"] != "mail.invalid" || cfg["channel_type"] != "mailer" {
		t.Fatalf("config %v", cfg)
	}
	if _, ok := cfg[coresecrets.ConfigLinksKey]; ok {
		t.Fatal("the reserved links key reached the plugin")
	}

	var details string
	if err := f.db.QueryRow(
		`SELECT details FROM audit_logs WHERE action = 'plugin.communication.config_read' AND entity_name = 'comm-mailer'`,
	).Scan(&details); err != nil {
		t.Fatalf("reading the audit row: %v", err)
	}
	if !strings.Contains(details, ch.ID) || !strings.Contains(details, "user1") {
		t.Fatalf("audit details %s lack the channel or the caller", details)
	}
	for _, leak := range []string{"vault-v1", "mail.invalid", "password"} {
		if strings.Contains(details, leak) {
			t.Fatalf("audit details %s carry %q", details, leak)
		}
	}
}

func TestBridgeUnknownChannelIsTheRuntimeNotFound(t *testing.T) {
	f := newChannelFixture(t)
	bridge := &HostBridge{app: &router.AppDeps{}, service: f.svc}
	if _, err := bridge.ChannelTypeOf(f.ctx, "missing"); !errors.Is(err, pluginruntime.ErrCommsChannelNotFound) {
		t.Fatalf("ChannelTypeOf = %v", err)
	}
	if _, err := bridge.DecryptedChannelConfig(f.ctx, "comm-x", "missing"); !errors.Is(err, pluginruntime.ErrCommsChannelNotFound) {
		t.Fatalf("DecryptedChannelConfig = %v", err)
	}
}
