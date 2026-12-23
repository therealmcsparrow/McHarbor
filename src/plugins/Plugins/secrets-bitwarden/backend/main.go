// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the secrets-bitwarden plugin: a secret-source for Bitwarden Secrets Manager read
// with a machine account's access token. Values are decrypted in the plugin; nothing is stored.
package main

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// BitwardenPlugin is the singleton the host dispatches to.
type BitwardenPlugin struct {
	manifest plugin.Manifest
	handler  *handler
}

// Manifest returns the parsed plugin.yaml.
func (p *BitwardenPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts get and test; the host wraps both in the secrets.use gate plugin.yaml declares.
func (p *BitwardenPlugin) RegisterRoutes(reg plugin.Registry) error {
	reg.Protected(http.MethodPost, "/api/secrets-bitwarden/get", p.handler.handleGet)
	reg.Protected(http.MethodPost, "/api/secrets-bitwarden/test", p.handler.handleTest)
	return nil
}

// RegisterMenu adds nothing: sources are managed on the host's Security page.
func (p *BitwardenPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets adds nothing.
func (p *BitwardenPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes adds nothing.
func (p *BitwardenPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions adds nothing: both routes are gated on the host's secrets.use.
func (p *BitwardenPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// Init needs nothing from the host.
func (p *BitwardenPlugin) Init(_ context.Context, _ plugin.HostContext) error { return nil }

// Shutdown has nothing to release.
func (p *BitwardenPlugin) Shutdown(_ context.Context) error { return nil }

var _ plugin.Plugin = (*BitwardenPlugin)(nil)

// Plugin is the exported symbol plugin.Open looks up.
var Plugin plugin.Plugin = &BitwardenPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "secrets-bitwarden",
		Name:    "Bitwarden Secrets Manager",
		Version: "1.0.0-rc.1",
	},
	handler: &handler{client: newBWClient()},
}
