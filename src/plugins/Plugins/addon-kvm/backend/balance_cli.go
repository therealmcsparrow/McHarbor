// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliBalanceGroupFlags are the body flags of group create and update. The pool and bridge-map
// flags carry flat specs the server parses, because the CLI contract has no map-valued flag.
func cliBalanceGroupFlags(create bool) []plugin.CLIFlag {
	name := cliBodyString("name", "name", "the group's name")
	if create {
		name = cliBodyStringRequired("name", "name", "the group's name")
	}
	return []plugin.CLIFlag{
		name,
		cliBodyStrings("host", "environmentIds", "an environment ID in the group; repeat for each host (two or more)"),
		cliBodyString("mode", "mode", "recommend, approval or automatic"),
		cliBodyString("window", "windowCron", "cron expression of the automatic window"),
		cliBodyInt("threshold", "imbalanceThreshold", "", "imbalance score below which nothing moves (1-100)", false),
		cliBodyInt("max-moves", "maxMoves", "", "most guests one run moves (1-50)", false),
		cliBodyInt("cpu-weight", "cpuWeightPct", "", "share of the load score that comes from processor use (0-100)", false),
		cliBodyBool("require-approval", "requireApproval", "", "hold every apply and automatic run in the approvals queue until someone else approves it"),
		cliBodyString("default-pool", "defaultPoolSpec", "pool for a host with none of its own: pool or pool|backend|target"),
		cliBodyStrings("pool", "poolSpecs", "pool for one host: host=pool or host=pool|backend|target; repeatable"),
		cliBodyStrings("bridge-map", "bridgeMapSpecs", "rename a bridge on a target: host:source=target, or source=target for every host; repeatable"),
	}
}

// kvmBalanceCommands is `mcharbor kvm balance ...`: look at the groups, ask a group what it would
// move, apply that plan, and read what moved.
func kvmBalanceCommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"balance", "group", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/vm-balancing/groups",
			Needs: "compute.balance.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				cliCol("ID", "id"), cliCol("NAME", "name"), cliCol("MODE", "mode"),
				cliCol("ENABLED", "enabled"), cliCol("THRESHOLD", "imbalanceThreshold"),
				cliCol("MAX-MOVES", "maxMoves"), cliCol("WINDOW", "windowCron"), cliCol("ERROR", "lastError"),
			},
			Short:   "List virtual machine balancing groups",
			Example: "mcharbor kvm balance group list",
		},
		{
			Path: []string{"balance", "group", "create"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/vm-balancing/groups",
			Needs: "compute.balance.manage", Risk: plugin.RiskSafe, Body: plugin.BodyFlags,
			Flags: cliBalanceGroupFlags(true),
			Short: "Create a balancing group",
			Long: "A group balances guests across two or more hosts (environment IDs). A host with no guests " +
				"needs a pool: --default-pool or --pool. A bridge the target names differently is mapped with " +
				"--bridge-map; the target bridge must exist on that host.",
			Example: "mcharbor kvm balance group create --name lab --host env1 --host env2 --mode approval " +
				"--default-pool 'pool1|dir|/srv/vms' --bridge-map env2:br0=vmbr0",
		},
		{
			Path: []string{"balance", "group", "update"}, Kind: plugin.CLIAction,
			Method: http.MethodPut, Route: "/api/vm-balancing/groups/{id}", Args: []string{"id"},
			Needs: "compute.balance.manage", Risk: plugin.RiskDisruptive, Body: plugin.BodyFlags,
			Flags: cliBalanceGroupFlags(false),
			Short: "Change a balancing group",
			Long: "A flag left out keeps what is stored. --pool and --bridge-map replace the whole stored set " +
				"of that kind, so repeat every entry you want to keep.",
			Example: "mcharbor kvm balance group update <group-id> --mode automatic --window '0 2 * * *'",
		},
		{
			Path: []string{"balance", "group", "delete"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/vm-balancing/groups/{id}", Args: []string{"id"},
			Needs: "compute.balance.manage", Risk: plugin.RiskIrreversible,
			Short:   "Delete a balancing group and its rules",
			Long:    "The move history stays as the record. Guests are not touched.",
			Example: "mcharbor kvm balance group delete <group-id>",
		},
		{
			Path: []string{"balance", "plan"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/vm-balancing/groups/{id}/plan", Args: []string{"id"},
			Needs: "compute.balance.view", Risk: plugin.RiskSafe,
			Short: "Show the moves a balancing group would make now",
			Long: "Computes the recommended moves with the imbalance score before and after. " +
				"Nothing is changed.",
			Example: "mcharbor kvm balance plan <group-id> -o json",
		},
		{
			Path: []string{"balance", "apply"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/vm-balancing/groups/{id}/apply", Args: []string{"id"},
			Needs: "compute.balance.manage", Risk: plugin.RiskDisruptive, Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				cliBodyBool("all", "all", "true", "approve every move of the plan as computed now"),
			},
			Short: "Apply the moves of a balancing group's current plan",
			Long: "Live-migrates the guests the plan names, one at a time, in the background. " +
				"A group set to recommend only refuses. You need vm.migrate on every host in the group.",
			Example: "mcharbor kvm balance apply <group-id>",
		},
		{
			Path: []string{"balance", "moves"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/vm-balancing/moves",
			Needs: "compute.balance.view", Risk: plugin.RiskSafe,
			Flags: []plugin.CLIFlag{cliQueryString("group", "group", "only the moves of one balancing group")},
			Columns: []plugin.CLIColumn{
				cliCol("VM", "vmName"), cliCol("FROM", "from"), cliCol("TO", "to"), cliCol("BY", "trigger"),
				cliCol("REASON", "reason"), cliCol("STATUS", "status"), cliCol("ERROR", "error"),
				cliColF("WHEN", "createdAt", "age"),
			},
			Short:   "List recent balancing moves",
			Example: "mcharbor kvm balance moves --group <group-id>",
		},
	}
}
