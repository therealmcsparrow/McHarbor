// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the Go side of the addon-ingress plugin: a managed Caddy
// reverse proxy per Docker environment with routes and automatic TLS.
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// IngressPlugin is the singleton the host dispatches to.
type IngressPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
	handler  *Handler
	svc      *Service
}

// Plugin is the symbol the host looks up after dlopen. The handler exists
// before Init because the loader registers routes first and the route table
// captures method values of this exact object.
var Plugin plugin.Plugin = &IngressPlugin{manifest: manifest, handler: &Handler{}}

var _ plugin.Plugin = (*IngressPlugin)(nil)

var manifest = plugin.Manifest{
	Schema:  "mcharbor.plugin/v1",
	Slug:    "addon-ingress",
	Name:    "Ingress and TLS",
	Version: "2026.12.01",
	Author:  "McSparrow",
	License: "McHarbor",
	Desc: "Publish containers under their own hostname with automatic HTTPS. Installs and manages a Caddy " +
		"reverse proxy per environment, with routes, redirects, basic-auth, IP allow-lists and certificate expiry.",
	AddsPerms: []plugin.PermissionDecl{
		{Key: "ingress.view", Scope: "env", Category: "Plugins", Description: "Allows viewing the ingress controller, its routes and certificate expiry."},
		{Key: "ingress.manage", Scope: "env", Category: "Plugins", Description: "Allows installing the ingress controller and creating, changing and reloading routes."},
		{Key: "ingress.delete", Scope: "env", Category: "Plugins", Description: "Allows deleting routes and removing the ingress controller."},
	},
}

// Manifest returns the plugin manifest.
func (p *IngressPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts the API; permissions are enforced from plugin.yaml.
func (p *IngressPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := p.handler
	reg.Protected(http.MethodGet, "/api/ingress/controller", h.HandleStatus)
	reg.Protected(http.MethodPost, "/api/ingress/controller", h.HandleInstall)
	reg.Protected(http.MethodDelete, "/api/ingress/controller", h.HandleUninstall)
	reg.Protected(http.MethodPost, "/api/ingress/controller/reload", h.HandleReload)
	reg.Protected(http.MethodPost, "/api/ingress/controller/upgrade", h.HandleUpgrade)
	reg.Protected(http.MethodGet, "/api/ingress/routes", h.HandleRouteList)
	reg.Protected(http.MethodPost, "/api/ingress/routes", h.HandleRouteCreate)
	reg.Protected(http.MethodPut, "/api/ingress/routes/{id}", h.HandleRouteUpdate)
	reg.Protected(http.MethodDelete, "/api/ingress/routes/{id}", h.HandleRouteDelete)
	reg.Protected(http.MethodGet, "/api/ingress/certificates", h.HandleCertList)
	reg.Protected(http.MethodGet, "/api/ingress/links", h.HandleServiceLinks)
	reg.Protected(http.MethodGet, "/api/ingress/metrics", h.HandleMetrics)
	reg.Protected(http.MethodPost, "/api/ingress/upstreams", h.HandleUpstream)
	reg.Protected(http.MethodPost, "/api/ingress/sleep", h.HandleSleep)
	reg.Protected(http.MethodPost, "/api/ingress/hostnames", h.HandleHostnameRequest)
	reg.Protected(http.MethodGet, "/api/ingress/hostnames", h.HandleHostnameStatus)
	reg.Protected(http.MethodDelete, "/api/ingress/hostnames", h.HandleHostnameRelease)
	return nil
}

// RegisterMenu is a no-op; the sidebar entry comes from plugin.yaml.
func (p *IngressPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is a no-op.
func (p *IngressPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is a no-op.
func (p *IngressPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions publishes the plugin's keys to the role editor.
func (p *IngressPlugin) RegisterPermissions(reg plugin.AccessRegistry) error {
	for _, decl := range p.manifest.AddsPerms {
		if err := reg.AddPermission(decl); err != nil {
			return fmt.Errorf("ingress: add permission %s: %w", decl.Key, err)
		}
	}
	return nil
}

// RegisterAdapters contributes the exposure facet to the shared reports.
func (p *IngressPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	if err := reg.Reporting().Register(ingressReportSpec(), &reportProvider{plugin: p}); err != nil {
		return fmt.Errorf("ingress: register report provider: %w", err)
	}
	return nil
}

// Init attaches the host services to the handler created at load time.
func (p *IngressPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	var pool dockerPool
	if host.DockerPool != nil {
		if accessor, ok := host.DockerPool.ForKind("docker").(plugin.DockerPoolAccessor); ok {
			pool = accessor
		}
	}
	if pool == nil && host.Logger != nil {
		host.Logger.Warn("ingress: no docker pool from host; every request will fail to connect")
	}
	p.svc = &Service{st: &store{db: host.DB}, eng: &moby{pool: pool}}
	p.handler.attach(p.svc, host.Logger, host.Audit)
	if host.Logger != nil {
		host.Logger.Info("ingress: ready")
	}
	return nil
}

// Shutdown has nothing to release: Docker clients belong to the host pool.
func (p *IngressPlugin) Shutdown(_ context.Context) error { return nil }
