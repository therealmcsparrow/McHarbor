// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the ServiceNow ITSM comm plugin: a notification adapter whose client also
// opens, notes and resolves ServiceNow incidents (or Event Management events) through the
// host's incident lifecycle.
package main

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// channelType is the communication_channels.channel_type value this plugin owns.
const channelType = "servicenow"

// ServiceNowPlugin is the singleton the host dispatches to.
type ServiceNowPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
}

// Manifest returns the identity the loader checks against plugin.yaml.
func (p *ServiceNowPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterMenu is empty: channels are managed under Settings → Communication.
func (p *ServiceNowPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is empty: an ITSM plugin contributes no dashboard widgets.
func (p *ServiceNowPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is empty: the host's itsm-* workflow nodes drive every ITSM plugin.
func (p *ServiceNowPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions is empty because the host registers adds_permissions from the manifest.
func (p *ServiceNowPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// RegisterAdapters registers the client; the host discovers the incident interfaces by type
// assertion on it, so the lifecycle needs no registration of its own.
func (p *ServiceNowPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	return reg.Notification().Register(
		plugin.NotificationAdapterSpec{
			ChannelType: channelType,
			Slug:        p.manifest.Slug,
			DisplayName: "ServiceNow",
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
func (p *ServiceNowPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	if host.Audit == nil {
		return nil
	}
	if err := host.Audit.Emit("plugin.comm-servicenow.init", map[string]any{"slug": p.manifest.Slug}); err != nil {
		return fmt.Errorf("comm-servicenow: audit init: %w", err)
	}
	return nil
}

// Shutdown drops cached OAuth tokens so a reload never reuses one minted for old credentials.
func (p *ServiceNowPlugin) Shutdown(_ context.Context) error {
	tokens.reset()
	return nil
}

// logError writes to the host log once Init has handed the plugin one.
func (p *ServiceNowPlugin) logError(msg string, args ...any) {
	if p.host.Logger != nil {
		p.host.Logger.Error(msg, args...)
	}
}

var _ plugin.Plugin = (*ServiceNowPlugin)(nil)

// Plugin is the symbol plugin.Open looks up; Version must equal plugin.yaml's version.
var Plugin plugin.Plugin = &ServiceNowPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "comm-servicenow",
		Name:    "ServiceNow",
		Version: "2026.12.02-rc.1",
	},
}
