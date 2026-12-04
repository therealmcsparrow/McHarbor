// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// cliRootName is the command group this plugin owns in the mcharbor CLI.
const cliRootName = "podman"

func podCol(header, path string) plugin.CLIColumn {
	return plugin.CLIColumn{Header: header, Path: path}
}

// RegisterCLI declares `mcharbor podman ...`. Every Route is the literal
// RegisterRoutes mounts, and Needs is the key plugin.yaml gates it with.
func (p *PodmanPlugin) RegisterCLI(reg plugin.CLIRegistry) error {
	if err := reg.Root(plugin.CLIRoot{Name: cliRootName, Short: "Manage Podman pods and Kubernetes YAML"}); err != nil {
		return fmt.Errorf("podman: register cli root: %w", err)
	}
	for _, cmd := range podmanCLICommands() {
		if err := reg.Add(cmd); err != nil {
			return fmt.Errorf("podman: register cli command %v: %w", cmd.Path, err)
		}
	}
	return nil
}

// podmanCLICommands is the whole command table. Kube YAML travels in a JSON
// --data file ({"yaml": "..."}) because the CLI sends only JSON bodies.
func podmanCLICommands() []plugin.CLICommand {
	podArg := []string{"id"}
	return []plugin.CLICommand{
		{
			Path: []string{"status"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/podman/status",
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{podCol("PODMAN", "podman"), podCol("API", "apiVersion"), podCol("REASON", "reason")},
			Short:   "Show whether the environment serves the Podman API",
			Example: "mcharbor podman status --env lab",
		},
		{
			Path: []string{"pods", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/podman/pods",
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				podCol("ID", "id"), podCol("NAME", "name"), podCol("STATUS", "status"),
				podCol("RUNNING", "runningCount"), podCol("CONTAINERS", "containerCount"), podCol("CREATED", "created"),
			},
			Short:   "List pods",
			Example: "mcharbor podman pods list --env lab",
		},
		{
			Path: []string{"pods", "get"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/podman/pods/{id}", Args: podArg,
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				podCol("ID", "id"), podCol("NAME", "name"), podCol("STATE", "state"),
				podCol("HOSTNAME", "hostname"), podCol("INFRA", "infraContainerId"),
			},
			Short:   "Inspect a pod",
			Example: "mcharbor podman pods get web --env lab",
		},
		{
			Path: []string{"pods", "rm"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/podman/pods/{id}", Args: podArg,
			Needs: "podman.pods.delete", Risk: plugin.RiskIrreversible, EnvScoped: true,
			Flags: []plugin.CLIFlag{{Name: "force", Type: plugin.FlagBool, Target: plugin.TargetQuery, Field: "force",
				Help: "also remove the pod's running containers"}},
			Short:   "Remove a pod",
			Example: "mcharbor podman pods rm web --env lab --confirm web",
		},
		{
			Path: []string{"pods", "action"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/podman/pods/{id}/{action}", Args: []string{"id", "action"},
			Needs: "podman.pods.manage", Risk: plugin.RiskDisruptive, EnvScoped: true,
			Short:   "Run start, stop, restart, pause, unpause or kill on a pod",
			Example: "mcharbor podman pods action web restart --env lab",
		},
		{
			Path: []string{"kube", "generate"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/podman/kube/generate/{name}", Args: []string{"name"},
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{podCol("YAML", "yaml")},
			Short:   "Print Kubernetes YAML generated from a pod",
			Example: "mcharbor podman kube generate web --env lab",
		},
		{
			Path: []string{"kube", "play"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/podman/kube/play",
			Needs: "podman.kube.manage", Risk: plugin.RiskDisruptive, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{{Name: "replace", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "replace",
				Help: "replace pods of the same name"}},
			Short:   "Create pods from Kubernetes YAML",
			Long:    "Pass the YAML as a JSON file: jq -Rs '{yaml: .}' app.yaml > app.json.",
			Example: "mcharbor podman kube play --env lab --data app.json",
		},
		{
			Path: []string{"kube", "down"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/podman/kube/down",
			Needs: "podman.kube.delete", Risk: plugin.RiskIrreversible, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{{Name: "force", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "force",
				Help: "also remove the volumes the YAML created"}},
			Short:   "Tear down what Kubernetes YAML created",
			Example: "mcharbor podman kube down --env lab --data app.json",
		},
	}
}
