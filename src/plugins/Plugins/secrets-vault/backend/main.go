// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the secrets-vault plugin: a secret-source for HashiCorp Vault and OpenBao KV v2.
// The host calls its two routes in-process while resolving ${secret:ext://...}; the plugin keeps no
// state and stores nothing, because the source's settings and login arrive with every call.
package main

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// VaultPlugin is the singleton the host dispatches to.
type VaultPlugin struct {
	manifest plugin.Manifest
	handler  *handler
}

// Manifest returns the parsed plugin.yaml.
func (p *VaultPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts get and test; the host wraps both in the secrets.use gate plugin.yaml declares.
func (p *VaultPlugin) RegisterRoutes(reg plugin.Registry) error {
	reg.Protected(http.MethodPost, "/api/secrets-vault/get", p.handler.handleGet)
	reg.Protected(http.MethodPost, "/api/secrets-vault/test", p.handler.handleTest)
	return nil
}

// RegisterMenu adds nothing: sources are managed on the host's Security page.
func (p *VaultPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets adds nothing.
func (p *VaultPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes adds nothing.
func (p *VaultPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions adds nothing: both routes are gated on the host's secrets.use.
func (p *VaultPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// Init needs nothing from the host; every call carries its own settings and login.
func (p *VaultPlugin) Init(_ context.Context, _ plugin.HostContext) error { return nil }

// Shutdown has nothing to release.
func (p *VaultPlugin) Shutdown(_ context.Context) error { return nil }

var _ plugin.Plugin = (*VaultPlugin)(nil)

// Plugin is the exported symbol plugin.Open looks up.
var Plugin plugin.Plugin = &VaultPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "secrets-vault",
		Name:    "HashiCorp Vault and OpenBao",
		Version: "1.0.0-rc.1",
	},
	handler: newHandler(newVaultClient()),
}
