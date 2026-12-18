// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns; `tunnel` is not one of the names the core CLI reserves.
const cliRootName = "tunnel"

func cliCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

func bodyString(name, field, help string, required bool) plugin.CLIFlag {
	return plugin.CLIFlag{Name: name, Type: plugin.FlagString, Target: plugin.TargetBody, Field: field, Required: required, Help: help}
}

// RegisterCLI declares the `tunnel` command group. Every Route is the literal RegisterRoutes mounts
// and plugin.yaml declares, and every Needs is the key that route enforces.
func (p *TunnelPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{Name: cliRootName, Short: "Manage Cloudflare Tunnel and Tailscale connectors"}); err != nil {
		return fmt.Errorf("tunnel: register cli root: %w", err)
	}
	for _, cmd := range tunnelCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("tunnel: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// tunnelCLICommands is the whole command table. Secrets are named, never typed: every credential
// flag takes the name of a vault secret, so no token lands in shell history.
func tunnelCLICommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/tunnel/tunnels",
			Needs: "tunnel.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				cliCol("ID", "id"), cliCol("NAME", "name"), cliCol("PROVIDER", "provider"),
				cliCol("PLACEMENT", "placement"), cliCol("STATE", "state"), cliCol("EXPOSED", "exposures"),
				cliCol("ERROR", "lastError"),
			},
			Short:   "List tunnels and their connector state",
			Example: "mcharbor tunnel list --env homelab",
		},
		{
			Path: []string{"create"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/tunnel/tunnels",
			Needs: "tunnel.manage", Risk: plugin.RiskSafe, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{
				bodyString("name", "name", "tunnel name, lower case", true),
				bodyString("provider", "provider", "cloudflare or tailscale", true),
				bodyString("placement", "placement", "environment (one connector) or stack (sidecar)", true),
				bodyString("token-secret", "tokenSecret", "vault secret holding the Cloudflare tunnel token or the Tailscale auth key", true),
				bodyString("stack", "stack", "compose project to join, for the stack placement", false),
				bodyString("network", "network", "network to join; defaults to <stack>_default", false),
				bodyString("account-id", "accountId", "Cloudflare account id", false),
				bodyString("tunnel-id", "tunnelId", "Cloudflare tunnel UUID", false),
				bodyString("zone-id", "zoneId", "Cloudflare zone id", false),
				bodyString("zone-name", "zoneName", "Cloudflare zone DNS name, such as example.com", false),
				bodyString("api-token-secret", "apiTokenSecret", "vault secret holding the Cloudflare API token", false),
				bodyString("node-name", "nodeName", "Tailscale hostname of the node", false),
				bodyString("tailnet-domain", "tailnetDomain", "your tailnet name ending in .ts.net, required for tailscale", false),
			},
			Short: "Create a tunnel and start its connector",
			Long: "The connector token, auth key and API token are vault secrets named on the command line; " +
				"their values are read by the server and never pass through the CLI.",
			Example: "mcharbor tunnel create --env homelab --name edge --provider cloudflare --placement environment " +
				"--token-secret cf-connector --api-token-secret cf-api --account-id ACCOUNT --tunnel-id UUID --zone-id ZONE --zone-name example.com",
		},
		{
			Path: []string{"expose"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/tunnel/tunnels/{id}/exposures", Args: []string{"id"},
			Needs: "tunnel.manage", Risk: plugin.RiskDisruptive, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{
				bodyString("hostname", "hostname", "the public hostname", true),
				bodyString("target", "target", "the container or service name to publish", true),
				{Name: "port", Type: plugin.FlagInt, Target: plugin.TargetBody, Field: "port", Required: true, Help: "the target's port, 1-65535"},
				{Name: "listen-port", Type: plugin.FlagInt, Target: plugin.TargetBody, Field: "listenPort", Help: "Tailscale HTTPS port: 443, 8443 or 10000"},
				{Name: "funnel", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "funnel", Help: "Tailscale only: also open it to the whole internet; needs --confirm-funnel"},
				{Name: "confirm-funnel", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "confirmFunnel", Help: "confirm that --funnel exposes the service to the whole internet"},
			},
			Short:   "Publish a service through a tunnel",
			Long:    "Cloudflare: writes the tunnel's ingress rule and a proxied CNAME in the zone. Tailscale: updates the node's serve configuration.",
			Example: "mcharbor tunnel expose TUNNEL_ID --env homelab --hostname app.example.com --target web --port 8080",
		},
		{
			Path: []string{"remove"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/tunnel/tunnels/{id}", Args: []string{"id"},
			Needs: "tunnel.delete", Risk: plugin.RiskIrreversible, EnvScoped: true,
			Flags: []plugin.CLIFlag{
				{Name: "force", Type: plugin.FlagBool, Target: plugin.TargetQuery, Field: "force", Help: "remove even if the provider refuses to withdraw a hostname"},
			},
			Short:   "Remove a tunnel, its connector and the hostnames it published",
			Long:    "Withdraws every hostname from the provider, then deletes the connector container and the network and volume it owns.",
			Example: "mcharbor tunnel remove TUNNEL_ID --env homelab --confirm TUNNEL_ID",
		},
	}
}
