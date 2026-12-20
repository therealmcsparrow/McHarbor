// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns in the mcharbor CLI.
const cliRootName = "topdesk"

var _ plugin.CLIProvider = (*TopdeskPlugin)(nil)

func tdCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

// channelFlag names the channel; every command reads one channel's config through the host.
func channelFlag() plugin.CLIFlag {
	return plugin.CLIFlag{Name: "channel", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "channel", Required: true,
		Help: "id of a TOPdesk communication channel"}
}

// RegisterCLI declares `mcharbor topdesk ...`. Every Route is the literal RegisterRoutes mounts,
// and Needs is the key plugin.yaml gates it with.
func (p *TopdeskPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{Name: cliRootName, Short: "Diagnose TOPdesk channels"}); err != nil {
		return fmt.Errorf("comm-topdesk: register cli root: %w", err)
	}
	for _, cmd := range tdCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("comm-topdesk: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// tdCLICommands is the whole command table. Both are read-only calls to TOPdesk; rotating the
// inbound webhook secret writes the channel and stays with the host's channel form.
func tdCLICommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"test"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: routeTest,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags:   []plugin.CLIFlag{channelFlag()},
			Columns: []plugin.CLIColumn{tdCol("CHANNEL", "channelId"), tdCol("OK", "ok")},
			Short:   "Run the channel's read-only connection test",
			Long:    "Proves read access and that every configured name (closure code, statuses, entry and call type, category, impact, urgency, priority) exists. Creates nothing.",
			Example: "mcharbor topdesk test --channel d1abc2def3",
		},
		{
			Path: []string{"incidents"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: routeIncidents,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags: []plugin.CLIFlag{channelFlag(), {Name: "limit", Type: plugin.FlagInt, Target: plugin.TargetQuery, Field: "limit",
				Help: "most incidents to list, 1 to 200 (default 50)"}},
			Columns: []plugin.CLIColumn{
				tdCol("NUMBER", "number"), tdCol("STATE", "state"), tdCol("STATUS", "status"), tdCol("ASSIGNEE", "assignee"),
				tdCol("MODIFIED", "modified"), tdCol("URL", "url"),
			},
			Short:   "List the open incidents McHarbor opened, with their remote state",
			Long:    "Reads TOPdesk, not McHarbor's ticket links: open incidents whose external number McHarbor set, among the newest 1000 open incidents.",
			Example: "mcharbor topdesk incidents --channel d1abc2def3 --limit 20",
		},
	}
}
