// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the comm-jira-service-management plugin: a Jira Service Management request and
// Operations alert channel that also implements the optional incident lifecycle contract.
package main

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// channelType is the communication_channels.channel_type value this plugin owns.
const channelType = "jira_service_management"

// JSMPlugin is the singleton the host loads through plugin.Open.
type JSMPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
}

// Manifest returns the manifest compiled into the .so, which the loader compares with plugin.yaml.
func (p *JSMPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterMenu is empty because the plugin surfaces only as a channel type.
func (p *JSMPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is empty because the plugin ships no dashboard widgets.
func (p *JSMPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is empty because the host's itsm-* workflow nodes already drive this channel.
func (p *JSMPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions is empty because adds_permissions in plugin.yaml declares the key.
func (p *JSMPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// RegisterAdapters registers the channel; the client also satisfies the incident lifecycle,
// webhook and poll interfaces, which the host discovers by type assertion.
func (p *JSMPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	return reg.Notification().Register(plugin.NotificationAdapterSpec{
		ChannelType:  channelType,
		Slug:         p.manifest.Slug,
		DisplayName:  "Jira Service Management",
		Icon:         "plugin.svg",
		Description:  p.manifest.Desc,
		Capabilities: plugin.NotificationAdapterCapabilities{EncryptedCredentials: true},
		ConfigSchema: configSchema(),
	}, NewClient(nil))
}

// Init records the plugin start in the audit log and fails the load when that is impossible.
func (p *JSMPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	if host.Audit == nil {
		return nil
	}
	if err := host.Audit.Emit("plugin.comm-jira-service-management.init", map[string]any{"slug": p.manifest.Slug}); err != nil {
		return fmt.Errorf("comm-jira-service-management: audit init: %w", err)
	}
	return nil
}

// Shutdown records the plugin stop in the audit log.
func (p *JSMPlugin) Shutdown(_ context.Context) error {
	if p.host.Audit == nil {
		return nil
	}
	if err := p.host.Audit.Emit("plugin.comm-jira-service-management.shutdown", nil); err != nil {
		return fmt.Errorf("comm-jira-service-management: audit shutdown: %w", err)
	}
	return nil
}

// logError writes to the host log once Init has handed the plugin one.
func (p *JSMPlugin) logError(msg string, args ...any) {
	if p.host.Logger != nil {
		p.host.Logger.Error(msg, args...)
	}
}

var _ plugin.Plugin = (*JSMPlugin)(nil)

// Plugin is the symbol plugin.Open looks up; Version must equal plugin.yaml's version.
var Plugin plugin.Plugin = &JSMPlugin{manifest: plugin.Manifest{
	Schema:  "mcharbor.plugin/v1",
	Slug:    "comm-jira-service-management",
	Name:    "Jira Service Management",
	Version: "2026.12.02-rc.1",
}}
