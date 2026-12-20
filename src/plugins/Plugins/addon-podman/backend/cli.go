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

// podmanCLICommands is the whole command table. Kube YAML and quadlet unit text
// travel in the body as a string, from --yaml and --content or a JSON --data file,
// because the CLI sends only JSON bodies.
func podmanCLICommands() []plugin.CLICommand {
	cmds := podmanPodCommands()
	cmds = append(cmds, podmanQuadletCommands()...)
	return append(cmds, podmanDataRootCommands()...)
}

// podmanPodCommands is the status, pod and kube commands.
func podmanPodCommands() []plugin.CLICommand {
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
			Flags: []plugin.CLIFlag{{Name: "remove-containers", Type: plugin.FlagBool, Target: plugin.TargetQuery, Field: "force",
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
			Flags: []plugin.CLIFlag{
				{Name: "kube-yaml", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "yaml",
					Help: "the Kubernetes YAML text, such as \"$(cat app.yaml)\""},
				{Name: "replace", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "replace",
					Help: "replace pods of the same name"},
			},
			Short:   "Create pods from Kubernetes YAML",
			Long:    "Pass the YAML with --kube-yaml \"$(cat app.yaml)\", or as a JSON file: jq -Rs '{yaml: .}' app.yaml > app.json.",
			Example: "mcharbor podman kube play --env lab --kube-yaml \"$(cat app.yaml)\"",
		},
		{
			Path: []string{"kube", "down"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/podman/kube/down",
			Needs: "podman.kube.delete", Risk: plugin.RiskIrreversible, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{
				{Name: "kube-yaml", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "yaml",
					Help: "the Kubernetes YAML text, such as \"$(cat app.yaml)\""},
				{Name: "remove-volumes", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "force",
					Help: "also remove the volumes the YAML created"},
			},
			Short:   "Tear down what Kubernetes YAML created",
			Example: "mcharbor podman kube down --env lab --kube-yaml \"$(cat app.yaml)\"",
		},
	}
}

// podmanQuadletCommands are the quadlet unit commands. The routes need a native agent environment.
func podmanQuadletCommands() []plugin.CLICommand {
	nameArg := []string{"name"}
	return []plugin.CLICommand{
		{
			Path: []string{"quadlets", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/podman/quadlets",
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{
				podCol("NAME", "name"), podCol("KIND", "kind"), podCol("SERVICE", "service"),
				podCol("STATE", "activeState"), podCol("SIZE", "size"), podCol("MODIFIED", "modTime"),
			},
			Short:   "List the quadlet unit files on the agent host",
			Example: "mcharbor podman quadlets list --env lab",
		},
		{
			Path: []string{"quadlets", "get"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/podman/quadlets/{name}", Args: nameArg,
			Needs: "podman.quadlets.manage", Risk: plugin.RiskSafe, EnvScoped: true,
			Columns: []plugin.CLIColumn{podCol("NAME", "name"), podCol("CONTENT", "content")},
			Short:   "Print a quadlet unit file",
			Long:    "A unit's Environment lines may carry secrets, so the read needs podman.quadlets.manage and is audited at warning.",
			Example: "mcharbor podman quadlets get web.container --env lab",
		},
		{
			Path: []string{"quadlets", "put"}, Kind: plugin.CLIAction,
			Method: http.MethodPut, Route: "/api/podman/quadlets/{name}", Args: nameArg,
			Needs: "podman.quadlets.manage", Risk: plugin.RiskSafe, EnvScoped: true, Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{{Name: "content", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "content",
				Help: "the unit file text, such as \"$(cat web.container)\""}},
			Short:   "Write a quadlet unit file",
			Long:    "Pass the text with --content \"$(cat web.container)\", or as a JSON file: jq -Rs '{content: .}' web.container > web.json.",
			Example: "mcharbor podman quadlets put web.container --env lab --content \"$(cat web.container)\"",
		},
		{
			Path: []string{"quadlets", "rm"}, Kind: plugin.CLIAction,
			Method: http.MethodDelete, Route: "/api/podman/quadlets/{name}", Args: nameArg,
			Needs: "podman.quadlets.manage", Risk: plugin.RiskIrreversible, EnvScoped: true,
			Short:   "Remove a quadlet unit file",
			Example: "mcharbor podman quadlets rm web.container --env lab --confirm web.container",
		},
		{
			Path: []string{"quadlets", "action"}, Kind: plugin.CLIAction,
			Method: http.MethodPost, Route: "/api/podman/quadlets/{name}/{action}", Args: []string{"name", "action"},
			Needs: "podman.quadlets.manage", Risk: plugin.RiskDisruptive, EnvScoped: true,
			Short:   "Start or stop a quadlet unit's service",
			Example: "mcharbor podman quadlets action web.container start --env lab",
		},
	}
}

// podmanDataRootCommands are the two read-only data-root commands. The stop, start and
// repoint steps stay with the host's move engine, which owns their ids, gates and audit trail.
func podmanDataRootCommands() []plugin.CLICommand {
	return []plugin.CLICommand{
		{
			Path: []string{"data-root", "list"}, Kind: plugin.CLIList,
			Method: http.MethodGet, Route: "/api/podman/data-root",
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Flags: []plugin.CLIFlag{{Name: "root", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "root",
				Help: "the data root to look under; defaults to the root the host last announced"}},
			Columns: []plugin.CLIColumn{
				podCol("KIND", "kind"), podCol("REF", "ref"), podCol("NAME", "name"),
				podCol("MOVABLE", "movable"), podCol("REASON", "reason"),
			},
			Short:   "List the pods and quadlets that keep data under a data root",
			Long:    "Also needs the global data_root.move permission.",
			Example: "mcharbor podman data-root list --env lab --root /srv/data",
		},
		{
			Path: []string{"data-root", "health"}, Kind: plugin.CLIGet,
			Method: http.MethodGet, Route: "/api/podman/data-root/health",
			Needs: "podman.pods.view", Risk: plugin.RiskSafe, EnvScoped: true,
			Flags: []plugin.CLIFlag{{Name: "ref", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "ref", Required: true,
				Help: "pod:<name> or quadlet:<file>"}},
			Columns: []plugin.CLIColumn{podCol("HEALTHY", "healthy")},
			Short:   "Report whether a pod or quadlet is healthy",
			Long:    "Also needs the global data_root.move permission, and podman.quadlets.manage for a quadlet ref.",
			Example: "mcharbor podman data-root health --env lab --ref pod:web",
		},
	}
}
