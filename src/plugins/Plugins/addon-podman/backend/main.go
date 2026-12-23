// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the Go side of the addon-podman plugin: Podman pods, Kubernetes YAML
// and quadlets on an environment whose engine serves the libpod API, directly or through
// its agent.
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// PodmanPlugin is the singleton the host dispatches to.
type PodmanPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
	handler  *Handler
	svc      *Service
	// availability reports pod state to the host's availability history; nil until
	// Init, after Shutdown, or on a host without the recorder.
	availability *availabilityFeed
}

// Plugin is the symbol the host looks up after dlopen. The handler exists
// before Init because the route table captures its method values first.
var Plugin plugin.Plugin = &PodmanPlugin{manifest: manifest, handler: &Handler{}}

var _ plugin.Plugin = (*PodmanPlugin)(nil)

var manifest = plugin.Manifest{
	Schema:  "mcharbor.plugin/v1",
	Slug:    "addon-podman",
	Name:    "Podman",
	Version: "2026.12.06-rc.1",
	Author:  "McSparrow",
	License: "McHarbor",
	Desc: "Podman pods, Kubernetes YAML and quadlets on Podman environments: list, inspect, start, stop and " +
		"remove pods, play and tear down Kubernetes YAML, generate YAML from a running pod, and manage " +
		"quadlet units on an agent host.",
	AddsPerms: []plugin.PermissionDecl{
		{Key: "podman.pods.view", Scope: "env", Category: "Plugins", Description: "Allows viewing Podman pods and generating Kubernetes YAML from them."},
		{Key: "podman.pods.manage", Scope: "env", Category: "Plugins", Description: "Allows starting, stopping, restarting, pausing and killing Podman pods."},
		{Key: "podman.pods.delete", Scope: "env", Category: "Plugins", Description: "Allows removing Podman pods."},
		{Key: "podman.kube.manage", Scope: "env", Category: "Plugins", Description: "Allows creating workloads from Kubernetes YAML with podman kube play."},
		{Key: "podman.kube.delete", Scope: "env", Category: "Plugins", Description: "Allows tearing down workloads created from Kubernetes YAML."},
		{Key: "podman.quadlets.manage", Scope: "env", Category: "Plugins", Description: "Allows reading, writing, removing, starting and stopping Podman quadlet units on an agent host."},
	},
}

// Manifest returns the plugin manifest.
func (p *PodmanPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes mounts the API; the gates and audit actions come from plugin.yaml.
func (p *PodmanPlugin) RegisterRoutes(reg plugin.Registry) error {
	h := p.handler
	reg.Protected(http.MethodGet, "/api/podman/status", h.HandleStatus)
	reg.Protected(http.MethodGet, "/api/podman/pods", h.HandleListPods)
	reg.Protected(http.MethodGet, "/api/podman/pods/{id}", h.HandleInspectPod)
	reg.Protected(http.MethodPost, "/api/podman/pods/{id}/{action}", h.HandlePodAction)
	reg.Protected(http.MethodDelete, "/api/podman/pods/{id}", h.HandleRemovePod)
	reg.Protected(http.MethodGet, "/api/podman/kube/generate/{name}", h.HandleGenerateKube)
	reg.Protected(http.MethodPost, "/api/podman/kube/play", h.HandlePlayKube)
	reg.Protected(http.MethodPost, "/api/podman/kube/down", h.HandleDownKube)
	reg.Protected(http.MethodGet, "/api/podman/quadlets", h.HandleListQuadlets)
	reg.Protected(http.MethodGet, "/api/podman/quadlets/{name}", h.HandleReadQuadlet)
	reg.Protected(http.MethodPut, "/api/podman/quadlets/{name}", h.HandleWriteQuadlet)
	reg.Protected(http.MethodDelete, "/api/podman/quadlets/{name}", h.HandleRemoveQuadlet)
	reg.Protected(http.MethodPost, "/api/podman/quadlets/{name}/{action}", h.HandleQuadletAction)
	reg.Protected(http.MethodGet, "/api/podman/data-root", h.HandleDataRootList)
	reg.Protected(http.MethodPost, "/api/podman/data-root/stop", h.HandleDataRootStop)
	reg.Protected(http.MethodPost, "/api/podman/data-root/repoint", h.HandleDataRootRepoint)
	reg.Protected(http.MethodPost, "/api/podman/data-root/start", h.HandleDataRootStart)
	reg.Protected(http.MethodGet, "/api/podman/data-root/health", h.HandleDataRootHealth)
	return nil
}

// RegisterMenu adds the sidebar entry; the loader reads it from here, not from plugin.yaml.
func (p *PodmanPlugin) RegisterMenu(reg plugin.MenuRegistry) error {
	if err := reg.Add(plugin.MenuItem{
		LabelNS: "podman", LabelKey: "nav.title", Path: "/plugins/addon-podman",
		Icon: "IconBoxMultiple", Required: "podman.pods.view",
	}); err != nil {
		return fmt.Errorf("podman: add menu: %w", err)
	}
	return nil
}

// RegisterWidgets is a no-op: the pod count reaches the dashboard as an estate-source.
func (p *PodmanPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes is a no-op.
func (p *PodmanPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions publishes the plugin's keys to the role editor.
func (p *PodmanPlugin) RegisterPermissions(reg plugin.AccessRegistry) error {
	for _, decl := range p.manifest.AddsPerms {
		if err := reg.AddPermission(decl); err != nil {
			return fmt.Errorf("podman: add permission %s: %w", decl.Key, err)
		}
	}
	return nil
}

// RegisterAdapters contributes pods to the shared inventory facet.
func (p *PodmanPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	if err := reg.Reporting().Register(podmanReportSpec(), &reportProvider{plugin: p}); err != nil {
		return fmt.Errorf("podman: register report provider: %w", err)
	}
	return nil
}

// Init attaches the host's docker pool and agent bridge. Without the pool every request
// answers "unreachable", and without the bridge agent environments are refused, rather
// than the plugin failing to load.
func (p *PodmanPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	var pool poolAccessor
	if host.DockerPool != nil {
		if accessor, ok := host.DockerPool.ForKind("docker").(plugin.DockerPoolAccessor); ok {
			pool = accessor
		}
	}
	if pool == nil && host.Logger != nil {
		host.Logger.Warn("podman: no docker pool from host; every request will fail to connect")
	}
	res := newPoolResolver(pool)
	res.rpc = newAgentRPC(host.AgentRPC)
	if res.rpc == nil && host.Logger != nil {
		host.Logger.Info("podman: no agent bridge from host; agent environments will be refused")
	}
	p.svc = &Service{eng: res}
	if host.DB != nil {
		p.svc.specs = newKubeSpecStore(host.DB, host.Encryption)
		p.svc.log = host.Logger
	}
	// The role editor shows these labels instead of the raw keys; the host drops them on Shutdown.
	if host.RBAC != nil {
		for _, decl := range p.manifest.AddsPerms {
			host.RBAC.RegisterLabel(decl.Key, "podman", "permissions."+decl.Key+".label")
		}
	}
	p.handler.attach(p.svc, host.Logger, host.Audit, host.RBAC)
	p.startAvailabilityFeed()
	return nil
}

// Shutdown stops the availability poller; idle libpod connections close with the process.
func (p *PodmanPlugin) Shutdown(_ context.Context) error {
	p.stopAvailabilityFeed()
	return nil
}
