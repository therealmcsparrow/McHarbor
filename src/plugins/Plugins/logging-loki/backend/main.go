// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the Go side of the logging-loki plugin: a Loki log store, deployed behind a
// token-checking gateway or connected, with one log shipper per environment.
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// LokiPlugin is the singleton the host dispatches to.
type LokiPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
	handler  *Handler
}

// Plugin is the symbol the host looks up after dlopen. The handler exists before Init because
// the loader registers routes first and the route table captures this exact object's methods.
var Plugin plugin.Plugin = &LokiPlugin{manifest: manifest, handler: &Handler{}}

var _ plugin.Plugin = (*LokiPlugin)(nil)

var manifest = plugin.Manifest{
	Schema:  "mcharbor.plugin/v1",
	Slug:    "logging-loki",
	Name:    "Loki log store",
	Version: "2026.12.05-rc.1",
	Author:  "McSparrow",
	License: "McHarbor",
	Desc: "Keep container and pod logs after their containers are gone and search them from the Logs page, " +
		"in a Loki McHarbor deploys behind a token-checking gateway or one it connects to.",
	AddsPerms: []plugin.PermissionDecl{
		{Key: "loki.view", Scope: "env", Category: "Plugins", Description: "Allows viewing the log store's status, the shippers and each environment's retention."},
		{Key: "loki.query", Scope: "env", Category: "Plugins", Description: "Allows searching an environment's stored container and pod logs. Logs often contain secrets."},
		{Key: "loki.manage", Scope: "env", Category: "Plugins", Description: "Allows deploying or connecting the log store, deploying log shippers, downloading their manifests and setting retention."},
		{Key: "loki.delete", Scope: "env", Category: "Plugins", Description: "Allows removing the log store and log shippers. Removing the store deletes the stored logs."},
	},
}

// Manifest returns the plugin manifest.
func (p *LokiPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts the API; the host enforces each route's key from plugin.yaml.
func (p *LokiPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := p.handler
	reg.Protected(http.MethodGet, "/api/loki/store", h.HandleStatus)
	reg.Protected(http.MethodPost, "/api/loki/store", h.HandleDeploy)
	reg.Protected(http.MethodPost, "/api/loki/store/connect", h.HandleConnect)
	reg.Protected(http.MethodDelete, "/api/loki/store", h.HandleRemoveStore)
	reg.Protected(http.MethodPost, "/api/loki/store/test", h.HandleTest)
	reg.Protected(http.MethodGet, "/api/loki/shippers", h.HandleShippers)
	reg.Protected(http.MethodPost, "/api/loki/shippers/{env}", h.HandleDeployShipper)
	reg.Protected(http.MethodDelete, "/api/loki/shippers/{env}", h.HandleRemoveShipper)
	reg.Protected(http.MethodGet, "/api/loki/shippers/{env}/manifest", h.HandleManifest)
	reg.Protected(http.MethodGet, "/api/loki/kubernetes-manifest", h.HandleCapabilityManifest)
	reg.Protected(http.MethodPut, "/api/loki/tenants/{env}", h.HandleRetention)
	reg.Protected(http.MethodPost, "/api/loki/query", h.HandleQuery)
	reg.Protected(http.MethodGet, "/api/loki/labels", h.HandleLabels)
	return nil
}

// RegisterMenu is a no-op; the sidebar entry comes from plugin.yaml.
func (p *LokiPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets is a no-op.
func (p *LokiPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is a no-op.
func (p *LokiPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions publishes the plugin's keys to the role editor.
func (p *LokiPlugin) RegisterPermissions(reg plugin.AccessRegistry) error {
	for _, decl := range p.manifest.AddsPerms {
		if err := reg.AddPermission(decl); err != nil {
			return fmt.Errorf("loki: add permission %s: %w", decl.Key, err)
		}
	}
	return nil
}

// Init wires the host's services into the handler created at load time.
func (p *LokiPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	var pool dockerPool
	if host.DockerPool != nil {
		if accessor, isPool := host.DockerPool.ForKind("docker").(plugin.DockerPoolAccessor); isPool {
			pool = accessor
		}
	}
	svc := &Service{db: &db{h: host.DB}, eng: &moby{pool: pool}, loki: newLokiClient()}
	if host.Encryption != nil {
		svc.seal = host.Encryption
	}
	if host.RBAC != nil {
		svc.perms = host.RBAC
	}
	if host.Environments != nil {
		svc.envs = host.Environments
	}
	if view, isVault := host.Secrets.(vaultView); isVault && view != nil && view.Available() {
		svc.vault = view
	}
	var logger pluginLogger
	if host.Logger != nil {
		logger = host.Logger
	}
	var audits auditSink
	if host.Audit != nil {
		audits = host.Audit
	}
	p.handler.attach(svc, logger, audits)
	return nil
}

// Shutdown has nothing to stop: the plugin runs no background work, and the containers it
// manages keep running without it.
func (p *LokiPlugin) Shutdown(_ context.Context) error { return nil }
