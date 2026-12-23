// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the OpenText Service Management ITSM comm plugin: a notification adapter whose
// client also opens, comments and resolves incidents through the host's incident lifecycle.
package main

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// channelType is the communication_channels.channel_type value this plugin owns.
const channelType = "opentext_sm"

// OpenTextSMPlugin is the singleton the host dispatches to.
type OpenTextSMPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
}

// Manifest returns the identity the loader checks against plugin.yaml.
func (p *OpenTextSMPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes is empty: the host owns the channel CRUD and the inbound webhook route.
func (p *OpenTextSMPlugin) RegisterRoutes(_ plugin.Registry) error { return nil }

// RegisterMenu is empty: channels are managed under Settings → Communication.
func (p *OpenTextSMPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is empty: an ITSM plugin contributes no dashboard widgets.
func (p *OpenTextSMPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is empty: the host's incident workflow nodes drive every ITSM plugin.
func (p *OpenTextSMPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions is empty because the host registers adds_permissions from the manifest.
func (p *OpenTextSMPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// RegisterAdapters registers the client; the host discovers the incident interfaces by type
// assertion on it, so the lifecycle needs no registration of its own.
func (p *OpenTextSMPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	return reg.Notification().Register(
		plugin.NotificationAdapterSpec{
			ChannelType: channelType,
			Slug:        p.manifest.Slug,
			DisplayName: "OpenText Service Management",
			Icon:        "plugin.svg",
			Description: "OpenText Service Management (formerly SMAX) incident channel.",
			Capabilities: plugin.NotificationAdapterCapabilities{
				EncryptedCredentials: true,
			},
			ConfigSchema: configSchema(),
		},
		NewClient(nil),
	)
}

// Init records the plugin start in the audit log and fails the load when that is impossible.
func (p *OpenTextSMPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	if host.Audit == nil {
		return nil
	}
	if err := host.Audit.Emit("plugin.comm-opentext-sm.init", map[string]any{"slug": p.manifest.Slug}); err != nil {
		return fmt.Errorf("comm-opentext-sm: audit init: %w", err)
	}
	return nil
}

// Shutdown has nothing to release because the session-token cache lives in the Client and holds
// no credentials.
func (p *OpenTextSMPlugin) Shutdown(_ context.Context) error { return nil }

var _ plugin.Plugin = (*OpenTextSMPlugin)(nil)

// Plugin is the symbol plugin.Open looks up; Version must equal plugin.yaml's version.
var Plugin plugin.Plugin = &OpenTextSMPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "comm-opentext-sm",
		Name:    "OpenText Service Management",
		Version: "2026.12.02-rc.1",
	},
}
