// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns; `ingress` is not one of the
// names the core CLI reserves.
const cliRootName = "ingress"

// cliCol is a column with no renderer.
func cliCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

// cliBodyString sets a JSON body field and is skipped when left empty.
func cliBodyString(name, field, help string) plugin.CLIFlag {
	return plugin.CLIFlag{Name: name, Type: plugin.FlagString, Target: plugin.TargetBody,
		Field: field, Help: help}
}

// cliBodyStringRequired is cliBodyString for a field the route rejects without.
func cliBodyStringRequired(name, field, help string) plugin.CLIFlag {
	f := cliBodyString(name, field, help)
	f.Required = true
	return f
}

// cliBodyBool sets a boolean body field with no default, for the same reason.
func cliBodyBool(name, field, help string) plugin.CLIFlag {
	return plugin.CLIFlag{Name: name, Type: plugin.FlagBool, Target: plugin.TargetBody,
		Field: field, Help: help}
}

// RegisterCLI declares the `ingress` command group for the mcharbor CLI. Every
// Route is the literal RegisterRoutes mounts and plugin.yaml declares.
func (p *IngressPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{
		Name:  cliRootName,
		Short: "Manage ingress routes, certificates and the Caddy controller",
	}); err != nil {
		return fmt.Errorf("ingress: register cli root: %w", err)
	}
	for _, cmd := range ingressCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("ingress: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// ingressCLICommands is the whole command table. There is no `cert renew`:
// Caddy renews on its own and the plugin declares no renew route.
func ingressCLICommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"route", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/ingress/routes",
			Needs: "ingress.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				cliCol("ID", "id"), cliCol("HOST", "host"), cliCol("PATH", "pathPrefix"),
				cliCol("TARGET", "target"), cliCol("PORT", "port"),
				cliCol("REDIRECT-HTTPS", "redirectHttps"), cliCol("AUTH", "hasAuth"),
				cliCol("ERROR", "lastError"),
			},
			Short:   "List ingress routes",
			Example: "mcharbor ingress route list --env homelab",
		},
		{
			Path: []string{"route", "add"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/ingress/routes",
			Needs: "ingress.manage", Risk: plugin.RiskSafe, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{
				cliBodyStringRequired("host", "host", "the public hostname, lower case"),
				cliBodyStringRequired("target", "target", "the container or service name to proxy to"),
				{Name: "port", Type: plugin.FlagInt, Target: plugin.TargetBody, Field: "port", Required: true, Help: "the target's port, 1-65535"},
				cliBodyString("path-prefix", "pathPrefix", "route only this path prefix, such as /api"),
				cliBodyBool("strip-prefix", "stripPrefix", "remove the prefix before proxying"),
				cliBodyBool("redirect-https", "redirectHttps", "redirect HTTP to HTTPS (the server default is on)"),
				cliBodyString("auth-user", "authUser", "basic-auth user; set the password in --data"),
			},
			Short: "Publish a container under a hostname",
			Long: "The basic-auth password and the IP allow-list are deliberately not flags: " +
				"a password would land in shell history. Pass `password` and `allowIps` in a --data file.",
			Example: "mcharbor ingress route add --env homelab --host app.example.com --target web --port 8080",
		},
		{
			Path: []string{"route", "rm"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/ingress/routes/{id}", Args: []string{"id"},
			Needs: "ingress.delete", Risk: plugin.RiskIrreversible, EnvScoped: true,
			Short:   "Delete an ingress route",
			Long:    "Removes the route and re-applies the controller configuration; the hostname stops being served.",
			Example: "mcharbor ingress route rm ROUTE_ID --env homelab",
		},
		{
			Path: []string{"cert", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/ingress/certificates",
			Needs: "ingress.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				cliCol("HOST", "host"), cliCol("ISSUER", "issuer"),
				cliCol("EXPIRES", "notAfter"), cliCol("DAYS-LEFT", "daysLeft"),
			},
			Short:   "List certificate expiry per hostname",
			Example: "mcharbor ingress cert list --env homelab",
		},
		{
			Path: []string{"controller", "status"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/ingress/controller",
			Needs: "ingress.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				cliCol("INSTALLED", "installed"), cliCol("RUNNING", "running"), cliCol("STATE", "state"),
				cliCol("IMAGE", "image"), cliCol("ACME-EMAIL", "acmeEmail"),
				cliCol("ROUTES", "routeCount"), cliCol("ERROR", "lastError"),
			},
			Short:   "Show the ingress controller status",
			Example: "mcharbor ingress controller status --env homelab",
		},
		{
			Path: []string{"controller", "reload"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/ingress/controller/reload",
			Needs: "ingress.manage", Risk: plugin.RiskDisruptive, EnvScoped: true,
			Short: "Re-apply the stored routes to the controller",
			Long:  "Rewrites the Caddy configuration from the stored routes; a rejected configuration leaves the previous one running.",
		},
		{
			Path: []string{"controller", "upgrade"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/ingress/controller/upgrade",
			Needs: "ingress.manage", Risk: plugin.RiskDisruptive, EnvScoped: true,
			Short: "Recreate the controller on the current Caddy image",
			Long: "Recreates the proxy container on the pinned Caddy image, keeping routes and certificates, and applies the routes again; " +
				"connections drop for a moment. If the new controller does not come up, the previous one is restored. " +
				"Controllers installed before the pin need this for request-rate autoscaling.",
			Flags: []plugin.CLIFlag{{Name: "confirm", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "confirm", Help: "confirm the proxy is recreated", Required: true}},
		},
	}
}
