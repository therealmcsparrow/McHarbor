// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the secrets-1password plugin: a secret-source for 1Password, read with a service
// account through the 1Password SDK or through a self-hosted Connect server. It stores nothing.
package main

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// OnePasswordPlugin is the singleton the host dispatches to.
type OnePasswordPlugin struct {
	manifest plugin.Manifest
	handler  *handler
}

// Manifest returns the parsed plugin.yaml.
func (p *OnePasswordPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts get and test; the host wraps both in the secrets.use gate plugin.yaml declares.
func (p *OnePasswordPlugin) RegisterRoutes(reg plugin.Registry) error {
	reg.Protected(http.MethodPost, "/api/secrets-1password/get", p.handler.handleGet)
	reg.Protected(http.MethodPost, "/api/secrets-1password/test", p.handler.handleTest)
	return nil
}

// RegisterMenu adds nothing: sources are managed on the host's Security page.
func (p *OnePasswordPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets adds nothing.
func (p *OnePasswordPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes adds nothing.
func (p *OnePasswordPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions adds nothing: both routes are gated on the host's secrets.use.
func (p *OnePasswordPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// Init needs nothing from the host.
func (p *OnePasswordPlugin) Init(_ context.Context, _ plugin.HostContext) error { return nil }

// Shutdown has nothing to release.
func (p *OnePasswordPlugin) Shutdown(_ context.Context) error { return nil }

var _ plugin.Plugin = (*OnePasswordPlugin)(nil)

// Plugin is the exported symbol plugin.Open looks up.
var Plugin plugin.Plugin = &OnePasswordPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "secrets-1password",
		Name:    "1Password",
		Version: "2026.12.01",
	},
	handler: newHandler(),
}
