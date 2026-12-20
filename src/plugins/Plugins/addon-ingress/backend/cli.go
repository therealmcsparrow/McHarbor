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
	cmds := ingressRouteCommands()
	return append(cmds, ingressWAFCommands()...)
}

// ingressRouteCommands is the route, certificate and controller commands.
func ingressRouteCommands() []plugin.CLICommand {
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
			Flags: []plugin.CLIFlag{{Name: "confirm-recreate", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "confirm", Help: "confirm the proxy is recreated", Required: true}},
		},
	}
}

// cliBodyInt sets an integer body field.
func cliBodyInt(name, field, help string, required bool) plugin.CLIFlag {
	return plugin.CLIFlag{Name: name, Type: plugin.FlagInt, Target: plugin.TargetBody,
		Field: field, Required: required, Help: help}
}

// ingressWAFCommands are the firewall commands: the overview, settings, per-route mode,
// exclusions and the event feed.
func ingressWAFCommands() []plugin.CLICommand {
	routeArg := []string{"id"}
	return []plugin.CLICommand{
		{
			Path: []string{"waf", "status"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/ingress/waf",
			Needs: "ingress.waf.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				cliCol("PARANOIA", "settings.paranoiaLevel"), cliCol("THRESHOLD", "settings.inboundThreshold"),
				cliCol("BODY-LIMIT-MIB", "settings.requestBodyLimitMiB"), cliCol("ACTIVE", "active"),
				cliCol("IMAGE-AVAILABLE", "imageAvailable"), cliCol("IMAGE", "image"),
			},
			Short:   "Show the firewall settings and whether the controller enforces them",
			Long:    "The JSON output (--json) also lists every route with its mode and exclusions.",
			Example: "mcharbor ingress waf status --env homelab",
		},
		{
			Path: []string{"waf", "settings"}, Kind: plugin.CLIAction,
			Method: http.MethodPut, Route: "/api/ingress/waf",
			Needs: "ingress.waf.manage", Risk: plugin.RiskSafe, EnvScoped: true, Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				cliBodyInt("paranoia", "paranoiaLevel", "paranoia level, 1-4", true),
				cliBodyInt("threshold", "inboundThreshold", "inbound anomaly threshold, 1-100", true),
				cliBodyInt("body-limit-mib", "requestBodyLimitMiB", "request body the rules read, 1-1024 MiB (the default is 32)", true),
			},
			Short:   "Set the firewall paranoia level, threshold and body limit",
			Long:    "The route replaces all three values, so all three flags are required; read the current ones with waf status --json.",
			Example: "mcharbor ingress waf settings --env homelab --paranoia 2 --threshold 5 --body-limit-mib 32",
		},
		{
			Path: []string{"waf", "mode"}, Kind: plugin.CLIAction,
			Method: http.MethodPut, Route: "/api/ingress/routes/{id}/waf", Args: routeArg,
			Needs: "ingress.waf.manage", Risk: plugin.RiskDisruptive, EnvScoped: true, Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				cliBodyStringRequired("mode", "mode", "off, detect or block"),
				cliBodyBool("confirm-switch", "confirm", "acknowledge that the first enable recreates the proxy on the firewall image"),
			},
			Short: "Set a route's firewall mode",
			Long: "The first enable on an environment recreates the proxy on the firewall image and needs --confirm-switch, " +
				"and ingress.manage as well. Lowering a mode lowers protection and is recorded at warning.",
			Example: "mcharbor ingress waf mode ROUTE_ID --env homelab --mode block --yes",
		},
		{
			Path: []string{"waf", "exclude"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/ingress/routes/{id}/waf/exclusions", Args: routeArg,
			Needs: "ingress.waf.manage", Risk: plugin.RiskDisruptive, EnvScoped: true, Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				{Name: "kind", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "kind", Default: "rule",
					Help: "rule drops the rule for the route; target drops it for one named input"},
				cliBodyInt("rule", "ruleId", "the CRS rule id to exclude", true),
				cliBodyString("target-kind", "targetKind", "args, header or cookie, with --kind target"),
				cliBodyString("target-name", "targetName", "the argument, header or cookie name, with --kind target"),
				cliBodyString("note", "note", "why, up to 200 characters"),
			},
			Short:   "Exclude a firewall rule from a route",
			Long:    "Weakens the firewall for the route, so it is recorded at warning. Nothing typed here is rule syntax.",
			Example: "mcharbor ingress waf exclude ROUTE_ID --env homelab --rule 942100 --kind target --target-kind args --target-name q --yes",
		},
		{
			Path: []string{"waf", "exclusion", "rm"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/ingress/routes/{id}/waf/exclusions/{exId}", Args: []string{"id", "exId"},
			Needs: "ingress.waf.manage", Risk: plugin.RiskDisruptive, EnvScoped: true,
			Short:   "Remove a firewall exclusion from a route",
			Example: "mcharbor ingress waf exclusion rm ROUTE_ID EXCLUSION_ID --env homelab --yes",
		},
		{
			Path: []string{"waf", "events"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/ingress/waf/events",
			Needs: "ingress.waf.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Flags: []plugin.CLIFlag{
				{Name: "route", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "route", Help: "only this route id"},
				{Name: "since", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "since", Help: "only events after this RFC 3339 time"},
			},
			Columns: []plugin.CLIColumn{
				cliCol("AT", "at"), cliCol("HOST", "host"), cliCol("PATH", "path"), cliCol("RULE", "ruleId"),
				cliCol("ACTION", "action"), cliCol("MESSAGE", "message"), cliCol("CLIENT-NET", "clientNet"),
			},
			Short:   "List recent firewall events",
			Example: "mcharbor ingress waf events --env homelab --since 2026-12-20T00:00:00Z",
		},
	}
}
