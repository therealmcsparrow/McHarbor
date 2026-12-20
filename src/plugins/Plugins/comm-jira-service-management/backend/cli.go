// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns in the mcharbor CLI.
const cliRootName = "jsm"

var _ plugin.CLIProvider = (*JSMPlugin)(nil)

func jsmCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

// channelFlag names the channel; every command reads one channel's config through the host.
func channelFlag() plugin.CLIFlag {
	return plugin.CLIFlag{Name: "channel", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "channel", Required: true,
		Help: "id of a Jira Service Management communication channel"}
}

// RegisterCLI declares `mcharbor jsm ...`. Every Route is the literal RegisterRoutes mounts, and
// Needs is the key plugin.yaml gates it with.
func (p *JSMPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{Name: cliRootName, Short: "Diagnose Jira Service Management channels"}); err != nil {
		return fmt.Errorf("comm-jira-service-management: register cli root: %w", err)
	}
	for _, cmd := range jsmCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("comm-jira-service-management: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// jsmCLICommands is the whole command table. All three are read-only calls to Jira.
func jsmCLICommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"test"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: routeTest,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags:   []plugin.CLIFlag{channelFlag()},
			Columns: []plugin.CLIColumn{jsmCol("CHANNEL", "channelId"), jsmCol("MODE", "mode"), jsmCol("OK", "ok")},
			Short:   "Run the channel's read-only connection test",
			Long:    "Proves the credentials, the service desk and the request type form (request mode) or the Operations API (alerts mode). Creates nothing.",
			Example: "mcharbor jsm test --channel d1abc2def3",
		},
		{
			Path: []string{"detect-cloud-id"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: routeCloudID,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags: []plugin.CLIFlag{channelFlag()},
			Columns: []plugin.CLIColumn{
				jsmCol("CHANNEL", "channelId"), jsmCol("CLOUD ID", "cloudId"), jsmCol("CONFIGURED", "configured"), jsmCol("MATCHES", "matches"),
			},
			Short:   "Report the Cloud ID alerts mode needs",
			Long:    "Reads the site's Cloud ID and compares it with the one saved on the channel. Jira Cloud only.",
			Example: "mcharbor jsm detect-cloud-id --channel d1abc2def3",
		},
		{
			Path: []string{"transitions"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: routeTransitions,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags: []plugin.CLIFlag{channelFlag(), {Name: "issue", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "issue",
				Required: true, Help: "issue key, such as OPS-42"}},
			Columns: []plugin.CLIColumn{jsmCol("ID", "id"), jsmCol("NAME", "name"), jsmCol("TO", "to"), jsmCol("RESOLVE", "resolve")},
			Short:   "List the transitions available from an issue's status",
			Long:    "RESOLVE marks the transition whose name matches the channel's Resolve transition setting.",
			Example: "mcharbor jsm transitions --channel d1abc2def3 --issue OPS-42",
		},
	}
}
