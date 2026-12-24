// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the secrets-keeper plugin: a secret-source for Keeper Secrets Manager, read with a
// Secrets Manager application's device configuration through Keeper's SDK. It stores nothing.
package main

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// KeeperPlugin is the singleton the host dispatches to.
type KeeperPlugin struct {
	manifest plugin.Manifest
	handler  *handler
}

// Manifest returns the parsed plugin.yaml.
func (p *KeeperPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts get and test; the host wraps both in the secrets.use gate plugin.yaml declares.
func (p *KeeperPlugin) RegisterRoutes(reg plugin.Registry) error {
	reg.Protected(http.MethodPost, "/api/secrets-keeper/get", p.handler.handleGet)
	reg.Protected(http.MethodPost, "/api/secrets-keeper/test", p.handler.handleTest)
	return nil
}

// RegisterMenu adds nothing: sources are managed on the host's Security page.
func (p *KeeperPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets adds nothing.
func (p *KeeperPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes adds nothing.
func (p *KeeperPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions adds nothing: both routes are gated on the host's secrets.use.
func (p *KeeperPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// Init needs nothing from the host.
func (p *KeeperPlugin) Init(_ context.Context, _ plugin.HostContext) error { return nil }

// Shutdown has nothing to release.
func (p *KeeperPlugin) Shutdown(_ context.Context) error { return nil }

var _ plugin.Plugin = (*KeeperPlugin)(nil)

// Plugin is the exported symbol plugin.Open looks up.
var Plugin plugin.Plugin = &KeeperPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "secrets-keeper",
		Name:    "Keeper Secrets Manager",
		Version: "2026.12.01",
	},
	handler: &handler{open: newKSMClient},
}
