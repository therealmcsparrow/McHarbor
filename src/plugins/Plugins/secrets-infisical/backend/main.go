// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the secrets-infisical plugin: a secret-source for Infisical projects reached with
// a machine identity's universal auth. It keeps no state; settings and login arrive with each call.
package main

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// InfisicalPlugin is the singleton the host dispatches to.
type InfisicalPlugin struct {
	manifest plugin.Manifest
	handler  *handler
}

// Manifest returns the parsed plugin.yaml.
func (p *InfisicalPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts get and test; the host wraps both in the secrets.use gate plugin.yaml declares.
func (p *InfisicalPlugin) RegisterRoutes(reg plugin.Registry) error {
	reg.Protected(http.MethodPost, "/api/secrets-infisical/get", p.handler.handleGet)
	reg.Protected(http.MethodPost, "/api/secrets-infisical/test", p.handler.handleTest)
	return nil
}

// RegisterMenu adds nothing: sources are managed on the host's Security page.
func (p *InfisicalPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets adds nothing.
func (p *InfisicalPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes adds nothing.
func (p *InfisicalPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions adds nothing: both routes are gated on the host's secrets.use.
func (p *InfisicalPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// Init needs nothing from the host.
func (p *InfisicalPlugin) Init(_ context.Context, _ plugin.HostContext) error { return nil }

// Shutdown has nothing to release.
func (p *InfisicalPlugin) Shutdown(_ context.Context) error { return nil }

var _ plugin.Plugin = (*InfisicalPlugin)(nil)

// Plugin is the exported symbol plugin.Open looks up.
var Plugin plugin.Plugin = &InfisicalPlugin{
	manifest: plugin.Manifest{
		Schema:  "mcharbor.plugin/v1",
		Slug:    "secrets-infisical",
		Name:    "Infisical",
		Version: "2026.12.01",
	},
	handler: &handler{client: newInfisicalClient()},
}
