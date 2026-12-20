// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns in the mcharbor CLI.
const cliRootName = "servicenow"

var _ plugin.CLIProvider = (*ServiceNowPlugin)(nil)

func snCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

// channelFlag names the channel; every command reads one channel's config through the host.
func channelFlag() plugin.CLIFlag {
	return plugin.CLIFlag{Name: "channel", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "channel", Required: true,
		Help: "id of a ServiceNow communication channel"}
}

// RegisterCLI declares `mcharbor servicenow ...`. Every Route is the literal RegisterRoutes
// mounts, and Needs is the key plugin.yaml gates it with.
func (p *ServiceNowPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{Name: cliRootName, Short: "Diagnose ServiceNow channels"}); err != nil {
		return fmt.Errorf("comm-servicenow: register cli root: %w", err)
	}
	for _, cmd := range snCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("comm-servicenow: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// snCLICommands is the whole command table. All three are read-only calls to the instance.
func snCLICommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"test"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: routeTest,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags:   []plugin.CLIFlag{channelFlag()},
			Columns: []plugin.CLIColumn{snCol("CHANNEL", "channelId"), snCol("MODE", "mode"), snCol("OK", "ok")},
			Short:   "Run the channel's read-only connection test",
			Long:    "Proves the credentials, incident (or em_event) access, the correlation_id length and the close_code choice. Creates nothing.",
			Example: "mcharbor servicenow test --channel d1abc2def3",
		},
		{
			Path: []string{"probe"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: routeProbe,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags: []plugin.CLIFlag{channelFlag()},
			Columns: []plugin.CLIColumn{
				snCol("MODE", "mode"), snCol("CORRELATION_ID LENGTH", "correlationIdLength"), snCol("FITS", "correlationIdFits"),
				snCol("CLOSE_CODE", "closeCode"), snCol("ACTIVE", "closeCodeActive"),
			},
			Short:   "Report the correlation_id length and whether the close_code choice is active",
			Long:    "An empty value means the integration user may not read sys_dictionary or sys_choice, so the setting is unknown.",
			Example: "mcharbor servicenow probe --channel d1abc2def3",
		},
		{
			Path: []string{"incidents"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: routeIncidents,
			Needs: usePermission, Risk: plugin.RiskSafe,
			Flags: []plugin.CLIFlag{channelFlag(), {Name: "limit", Type: plugin.FlagInt, Target: plugin.TargetQuery, Field: "limit",
				Help: "most incidents to list, 1 to 200 (default 50)"}},
			Columns: []plugin.CLIColumn{
				snCol("NUMBER", "number"), snCol("STATE", "state"), snCol("ASSIGNEE", "assignee"), snCol("UPDATED", "updated"), snCol("URL", "url"),
			},
			Short:   "List the open incidents McHarbor opened, with their remote state",
			Long:    "Reads the instance, not McHarbor's ticket links: every active incident whose correlation display is McHarbor. Incident mode only.",
			Example: "mcharbor servicenow incidents --channel d1abc2def3 --limit 20",
		},
	}
}
