// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the Go side of the addon-tunnel plugin: managed Cloudflare Tunnel and Tailscale
// connectors, per environment or per stack, with the hostnames they publish.
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// TunnelPlugin is the singleton the host dispatches to.
type TunnelPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
	handler  *Handler
	svc      *Service
	// stopJanitor ends the janitor goroutine; janitorDone closes when it has returned.
	stopJanitor context.CancelFunc
	janitorDone chan struct{}
}

// Plugin is the symbol the host looks up after dlopen. The handler exists before Init because the
// loader registers routes first and the route table captures method values of this exact object.
var Plugin plugin.Plugin = &TunnelPlugin{manifest: manifest, handler: &Handler{}}

var _ plugin.Plugin = (*TunnelPlugin)(nil)

var manifest = plugin.Manifest{
	Schema:  "mcharbor.plugin/v1",
	Slug:    "addon-tunnel",
	Name:    "Tunnels",
	Version: "2026.12.01-rc.1",
	Author:  "McSparrow",
	License: "McHarbor",
	Desc: "Publish services through a Cloudflare Tunnel or Tailscale without opening a port. Runs a managed " +
		"connector per environment or per stack, with tokens kept in the vault, and offers its hostnames to PR previews.",
	AddsPerms: []plugin.PermissionDecl{
		{Key: "tunnel.view", Scope: "env", Category: "Plugins", Description: "Allows viewing tunnels and the services they publish."},
		{Key: "tunnel.manage", Scope: "env", Category: "Plugins", Description: "Allows creating tunnels and publishing services through them."},
		{Key: "tunnel.delete", Scope: "env", Category: "Plugins", Description: "Allows removing tunnels, unpublishing services and cleaning up orphaned connectors."},
	},
}

// Manifest returns the plugin manifest.
func (p *TunnelPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts the API; permissions are enforced from plugin.yaml.
func (p *TunnelPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := p.handler
	reg.Protected(http.MethodGet, "/api/tunnel/tunnels", h.HandleTunnelList)
	reg.Protected(http.MethodPost, "/api/tunnel/tunnels", h.HandleTunnelCreate)
	reg.Protected(http.MethodDelete, "/api/tunnel/tunnels/{id}", h.HandleTunnelRemove)
	reg.Protected(http.MethodGet, "/api/tunnel/tunnels/{id}/exposures", h.HandleExposureList)
	reg.Protected(http.MethodGet, "/api/tunnel/tunnels/{id}/targets", h.HandleTargets)
	reg.Protected(http.MethodPost, "/api/tunnel/tunnels/{id}/exposures", h.HandleExpose)
	reg.Protected(http.MethodDelete, "/api/tunnel/tunnels/{id}/exposures/{exposureId}", h.HandleUnexpose)
	reg.Protected(http.MethodPost, "/api/tunnel/sweep", h.HandleSweep)
	reg.Protected(http.MethodPost, "/api/tunnel/hostnames", h.HandleHostnameRequest)
	reg.Protected(http.MethodGet, "/api/tunnel/hostnames", h.HandleHostnameStatus)
	reg.Protected(http.MethodDelete, "/api/tunnel/hostnames", h.HandleHostnameRelease)
	return nil
}

// RegisterMenu is a no-op; the sidebar entry comes from plugin.yaml.
func (p *TunnelPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is a no-op.
func (p *TunnelPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is a no-op.
func (p *TunnelPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions publishes the plugin's keys to the role editor.
func (p *TunnelPlugin) RegisterPermissions(reg plugin.AccessRegistry) error {
	for _, decl := range p.manifest.AddsPerms {
		if err := reg.AddPermission(decl); err != nil {
			return fmt.Errorf("tunnel: add permission %s: %w", decl.Key, err)
		}
	}
	return nil
}

// Init attaches the host services to the handler created at load time.
func (p *TunnelPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	var pool dockerPool
	if host.DockerPool != nil {
		if accessor, ok := host.DockerPool.ForKind("docker").(plugin.DockerPoolAccessor); ok {
			pool = accessor
		}
	}
	if pool == nil && host.Logger != nil {
		host.Logger.Warn("tunnel: no docker pool from host; every request will fail to connect")
	}
	p.svc = &Service{
		st: &store{db: host.DB}, eng: &moby{pool: pool}, cf: newCloudflare,
		vault: newVault(host.Secrets), reveal: host.RBAC, logger: host.Logger, audits: host.Audit,
	}
	p.handler.attach(p.svc, host.Logger, host.Audit)
	// The janitor outlives Init's context, so it gets its own, cancelled by Shutdown.
	janitorCtx, stop := context.WithCancel(context.Background())
	p.stopJanitor, p.janitorDone = stop, make(chan struct{})
	go func() {
		defer close(p.janitorDone)
		runJanitor(janitorCtx, janitorInterval, p.svc.ReconcileAll)
	}()
	if host.Logger != nil {
		host.Logger.Info("tunnel: ready")
	}
	return nil
}

// Shutdown stops the janitor and waits for it, bounded by ctx; Docker clients belong to the host pool.
func (p *TunnelPlugin) Shutdown(ctx context.Context) error {
	if p.stopJanitor == nil {
		return nil
	}
	p.stopJanitor()
	select {
	case <-p.janitorDone:
	case <-ctx.Done():
	}
	return nil
}
