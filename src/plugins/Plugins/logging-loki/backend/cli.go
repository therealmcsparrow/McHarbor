// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns in the mcharbor CLI.
const cliRootName = "loki"

var _ plugin.CLIProvider = (*LokiPlugin)(nil)

func lokiCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

// RegisterCLI declares `mcharbor loki ...`. Every Route is the literal RegisterRoutes mounts, and
// Needs is the key plugin.yaml gates it with.
func (p *LokiPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{Name: cliRootName, Short: "Inspect and manage the Loki log store"}); err != nil {
		return fmt.Errorf("loki: register cli root: %w", err)
	}
	for _, cmd := range lokiCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("loki: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// lokiCLICommands is the whole command table. A route that carries the environment in its path
// also needs it as ?env=, which the global --env flag supplies, so those commands take both and
// the server refuses a mismatch.
func lokiCLICommands() []plugin.CLICommand {
	envArg := []string{"env"}
	return []plugin.CLICommand{
		{
			Path: []string{"status"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/loki/store",
			Needs: "loki.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{lokiCol("CONFIGURED", "configured"), lokiCol("MODE", "mode"), lokiCol("URL", "url"),
				lokiCol("STATUS", "status"), lokiCol("LAST ERROR", "lastError"), lokiCol("SHARED TENANT", "sharedTenant")},
			Short:   "Show the log store: mode, address, status and last error",
			Example: "mcharbor loki status",
		},
		{
			Path: []string{"shipper", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/loki/shippers",
			Needs: "loki.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{lokiCol("ENVIRONMENT", "environmentId"), lokiCol("KIND", "kind"), lokiCol("TARGET", "target"),
				lokiCol("STATUS", "status"), lokiCol("LAST ERROR", "lastError"), lokiCol("UPDATED", "updatedAt")},
			Short:   "List each environment's log shipper",
			Example: "mcharbor loki shipper list",
		},
		{
			Path: []string{"shipper", "deploy"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/loki/shippers/{env}", Args: envArg,
			Needs: "loki.manage", Risk: plugin.RiskDisruptive, EnvScoped: true, Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				{Name: "kind", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "kind", Help: "docker or kubernetes"},
				{Name: "cluster", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "target", Help: "Kubernetes cluster id, for --kind kubernetes"},
				{Name: "acknowledge-shared-tenant", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "acknowledgeSharedTenant",
					Help: "accept that environments sharing a single-tenant connected Loki can forge each other's labels"},
			},
			Short:   "Deploy the log shipper of an environment",
			Long:    "The environment is the argument and also the global --env flag; the server refuses a mismatch.",
			Example: "mcharbor loki shipper deploy lab --env lab --kind docker",
		},
		{
			Path: []string{"shipper", "remove"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/loki/shippers/{env}", Args: envArg,
			Needs: "loki.delete", Risk: plugin.RiskIrreversible, EnvScoped: true,
			Short:   "Stop an environment's log shipper and revoke its push token",
			Long:    "The environment is the argument and also the global --env flag; the server refuses a mismatch. Confirm with --confirm <env>.",
			Example: "mcharbor loki shipper remove lab --env lab --confirm lab",
		},
		{
			Path: []string{"retention", "set"}, Kind: plugin.CLIAction,
			Method: http.MethodPut, Route: "/api/loki/tenants/{env}", Args: envArg,
			Needs: "loki.manage", Risk: plugin.RiskDisruptive, EnvScoped: true, Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				{Name: "days", Type: plugin.FlagInt, Target: plugin.TargetBody, Field: "retentionDays", Required: true, Help: "retention in days, 1 to 400"},
				{Name: "ingest-mb", Type: plugin.FlagInt, Target: plugin.TargetBody, Field: "ingestRateMb", Help: "ingest limit in MB per second, 1 to 100"},
			},
			Short:   "Set an environment's log retention and ingest limit",
			Long:    "The environment is the argument and also the global --env flag; the server refuses a mismatch. A connected Loki keeps its own retention and refuses this.",
			Example: "mcharbor loki retention set lab --env lab --days 30 --ingest-mb 10",
		},
	}
}
