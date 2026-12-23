// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the comm-topdesk plugin: a notification adapter whose client also opens,
// updates and closes TOPdesk incidents through the host's incident lifecycle.
package main

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// channelType is the communication_channels.channel_type value this plugin owns.
const channelType = "topdesk"

// TopdeskPlugin is the singleton the host dispatches to; it holds no vendor state because every
// call receives the channel's decrypted config.
type TopdeskPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
}

// Manifest returns the identity the loader checks against plugin.yaml.
func (p *TopdeskPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterMenu is empty: channels are managed under Settings → Communication.
func (p *TopdeskPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is empty: an ITSM plugin contributes no dashboard widgets.
func (p *TopdeskPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is empty: the host's itsm-* workflow nodes drive every ITSM plugin.
func (p *TopdeskPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions is empty because the host registers adds_permissions from the manifest.
func (p *TopdeskPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// RegisterAdapters registers the client; the host discovers the incident interfaces by type
// assertion on it, so the lifecycle needs no registration of its own.
func (p *TopdeskPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	return reg.Notification().Register(
		plugin.NotificationAdapterSpec{
			ChannelType: channelType,
			Slug:        p.manifest.Slug,
			DisplayName: "TOPdesk",
			Icon:        "plugin.svg",
			Description: p.manifest.Desc,
			Capabilities: plugin.NotificationAdapterCapabilities{
				EncryptedCredentials: true,
			},
			ConfigSchema: configSchema(),
		},
		NewClient(nil),
	)
}

// Init records the plugin start in the audit log and fails the load when that is impossible.
func (p *TopdeskPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	if host.Audit == nil {
		return nil
	}
	if err := host.Audit.Emit("plugin.comm-topdesk.init", map[string]any{"slug": p.manifest.Slug}); err != nil {
		return fmt.Errorf("comm-topdesk: audit init: %w", err)
	}
	return nil
}

// Shutdown has nothing to release because Basic auth keeps no session.
func (p *TopdeskPlugin) Shutdown(_ context.Context) error { return nil }

// logError writes to the host log once Init has handed the plugin one.
func (p *TopdeskPlugin) logError(msg string, args ...any) {
	if p.host.Logger != nil {
		p.host.Logger.Error(msg, args...)
	}
}

var _ plugin.Plugin = (*TopdeskPlugin)(nil)

// Plugin is the symbol plugin.Open looks up; Version must equal plugin.yaml's version.
var Plugin plugin.Plugin = &TopdeskPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "comm-topdesk",
		Name:    "TOPdesk",
		Version: "2026.12.02-rc.1",
		Desc:    "TOPdesk incident channel. Opens, updates and closes TOPdesk incidents for McHarbor alerts and reads their status back through an action sequence or polling.",
	},
}
