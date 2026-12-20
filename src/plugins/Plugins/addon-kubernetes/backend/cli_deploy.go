// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// deployCommands is the data root and deployment template set, one command per route.
func deployCommands() []plugin.CLICommand {
	templateFlags := []plugin.CLIFlag{
		clusterFlag(),
		{Name: "name", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "name", Required: true, Help: "workload name; its claim is <name>-data"},
		{Name: "namespace", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "namespace", Required: true, Help: "an existing namespace"},
		{Name: "image", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "image", Required: true, Help: "container image"},
		{Name: "port", Type: plugin.FlagInt, Target: plugin.TargetBody, Field: "port", Help: "container port; 0 or empty exposes none"},
		{Name: "storage-size", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "storageSize", Required: true, Help: "size of the data volume, such as 5Gi"},
		{Name: "mount-path", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "mountPath", Required: true, Help: "where the volume is mounted in the container"},
	}
	envNote := "Environment variables go in --data as {\"env\": [{\"name\": \"A\", \"value\": \"b\"}]}; they are plain values, not secret references."
	return []plugin.CLICommand{
		{
			Path: []string{"data-root", "get"}, Kind: plugin.CLIGet, Method: http.MethodGet, Route: routeDataRoot,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Short:   "Show the folder on a node that template workloads keep their data under",
			Long:    "Prints the root, the node it was checked on and when. With no root set, templates request storage from the cluster's default StorageClass.",
			Example: "mcharbor k8s data-root get",
		},
		{
			Path: []string{"data-root", "set"}, Kind: plugin.CLIAction, Method: http.MethodPut, Route: routeDataRoot,
			Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				clusterFlag(),
				bodyFlag("root", "root", "absolute folder on the node; empty clears the root"),
				bodyFlag("node", "node", "node the folder is on; the check runs there and volumes are pinned to it"),
				bodyFlag("namespace", "namespace", "namespace the check Pod runs in; defaults to kube-system"),
				bodyFlag("image", "image", "image of the check Pod; defaults to busybox"),
			},
			Needs: "kubernetes.data_root.manage", Risk: plugin.RiskDisruptive,
			Short: "Set or clear a cluster's data root",
			Long: "Runs a short-lived Pod on the node that mounts the folder, writes a marker file under <root>/k8s, reads it back and is deleted. " +
				"The root is stored only when that passes. Volumes that already exist keep their paths.",
			Example: "mcharbor k8s data-root set --root /srv/mcharbor --node worker-1 --yes",
		},
		{
			Path: []string{"deploy", "preview"}, Kind: plugin.CLIGet, Method: http.MethodPost, Route: routeTemplateDeployment + "/preview",
			Body: plugin.BodyBoth, Flags: templateFlags, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Short:   "Print the manifest the deployment template would create",
			Long:    "Changes nothing. With a data root set the manifest holds a hostPath PersistentVolume under <root>/k8s/<namespace>/<claim>, pinned to the validated node. " + envNote,
			Example: "mcharbor k8s deploy preview --name notes --namespace apps --image ghcr.io/example/notes:1.4.2 --storage-size 5Gi --mount-path /data -o json",
		},
		{
			Path: []string{"deploy", "template"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routeTemplateDeployment,
			Body: plugin.BodyBoth, Flags: templateFlags, Needs: "kubernetes.deploy", Risk: plugin.RiskDisruptive,
			Short: "Deploy a single-container workload with a volume for its data",
			Long: "Creates a Deployment with one replica and a PersistentVolumeClaim, in an existing namespace, and refuses a name that is already taken. " +
				"Storage is the data root when one is set, otherwise the cluster's default StorageClass. " + envNote,
			Example: "mcharbor k8s deploy template --name notes --namespace apps --image ghcr.io/example/notes:1.4.2 --storage-size 5Gi --mount-path /data --yes",
		},
	}
}
