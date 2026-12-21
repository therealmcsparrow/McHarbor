// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

const (
	routeArgoApps     = "/api/kubernetes/gitops/argocd/applications"
	routeArgoApp      = routeArgoApps + "/{namespace}/{name}"
	routeArgoSettings = "/api/kubernetes/gitops/argocd/settings"
	routeFlux         = "/api/kubernetes/gitops/flux"
	routeFluxObject   = routeFlux + "/{kind}/{namespace}/{name}"
)

// bodyFlag is a string flag that lands in the JSON body at field.
func bodyFlag(name, field, help string) plugin.CLIFlag {
	return plugin.CLIFlag{Name: name, Type: plugin.FlagString, Target: plugin.TargetBody, Field: field, Help: help}
}

// gitopsCommands is the Argo CD and Flux command set, one command per route.
func gitopsCommands() []plugin.CLICommand {
	appArgs := []string{"namespace", "name"}
	fluxArgs := []string{"kind", "namespace", "name"}
	return []plugin.CLICommand{
		{
			Path: []string{"argocd", "list"}, Kind: plugin.CLIList, Method: http.MethodGet, Route: routeArgoApps,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				{Header: "NAMESPACE", Path: "namespace"}, {Header: "NAME", Path: "name"},
				{Header: "PROJECT", Path: "project"}, {Header: "SYNC", Path: "syncStatus"},
				{Header: "HEALTH", Path: "healthStatus"}, {Header: "AUTOSYNC", Path: "autoSync"},
				{Header: "DRIFT", Path: "driftCount"}, {Header: "REPO", Path: "repoUrl"},
			},
			Short:   "List Argo CD applications",
			Long:    "Reads the Application objects through the cluster credential. An empty list on a cluster without Argo CD is not an error.",
			Example: "mcharbor k8s argocd list --cluster c8f2k1",
		},
		{
			Path: []string{"argocd", "show"}, Kind: plugin.CLIGet, Method: http.MethodGet, Route: routeArgoApp, Args: appArgs,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Short:   "Show one Argo CD application and its drifted resources",
			Example: "mcharbor k8s argocd show argocd web",
		},
		{
			Path: []string{"argocd", "diff"}, Kind: plugin.CLIGet, Method: http.MethodGet, Route: routeArgoApp + "/diff", Args: appArgs,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Short:   "Show the field-level diff of an Argo CD application",
			Long:    "Needs the Argo CD API token saved with `argocd connection set`; without one the response says available: false.",
			Example: "mcharbor k8s argocd diff argocd web -o json",
		},
		{
			Path: []string{"argocd", "diff-reveal"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routeArgoApp + "/diff/reveal", Args: appArgs,
			Body:  plugin.BodyFlags,
			Flags: []plugin.CLIFlag{clusterFlag()},
			Needs: "kubernetes.gitops.manage", Risk: plugin.RiskSafe,
			Short: "Show the field-level diff of an Argo CD application with its Helm values",
			Long: "Like `argocd diff` but Helm values are shown, except the values under keys named like a password, token, secret or key. " +
				"Every call is audited.",
			Example: "mcharbor k8s argocd diff-reveal argocd web -o json",
		},
		{
			Path: []string{"argocd", "sync"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routeArgoApp + "/sync", Args: appArgs,
			Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				clusterFlag(),
				bodyFlag("via", "via", "argocd or kubernetes; empty uses the cluster's default"),
				bodyFlag("revision", "revision", "revision to sync to; empty keeps the application's target"),
				{Name: "prune", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "prune", Help: "delete live resources Git no longer lists"},
			},
			Needs: "kubernetes.gitops.manage", Risk: plugin.RiskDisruptive,
			Short: "Sync an Argo CD application",
			Long: "--via kubernetes patches the Application directly and bypasses Argo CD's sync windows and RBAC. " +
				"--prune also needs kubernetes.delete, which the server checks; it deletes live resources.",
			Example: "mcharbor k8s argocd sync argocd web --via argocd --yes",
		},
		{
			Path: []string{"argocd", "refresh"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routeArgoApp + "/refresh", Args: appArgs,
			Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				clusterFlag(),
				{Name: "hard", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "hard", Help: "also drop Argo CD's manifest cache"},
			},
			Needs: "kubernetes.gitops.manage", Risk: plugin.RiskSafe,
			Short:   "Ask Argo CD to re-read an application's source",
			Example: "mcharbor k8s argocd refresh argocd web --hard",
		},
		{
			Path: []string{"argocd", "connection", "show"}, Kind: plugin.CLIGet, Method: http.MethodGet, Route: routeArgoSettings,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				{Header: "CLUSTER", Path: "clusterId"}, {Header: "SERVER", Path: "serverUrl"},
				{Header: "TOKEN", Path: "hasToken"}, {Header: "CA", Path: "hasCaCert"},
				{Header: "DEFAULT VIA", Path: "defaultSyncVia"}, {Header: "UPDATED", Path: "updatedAt", Format: "age"},
			},
			Short: "Show the Argo CD API connection of a cluster",
			Long:  "The token and CA bytes are never returned, only whether they are stored.",
		},
		{
			Path: []string{"argocd", "connection", "set"}, Kind: plugin.CLIAction, Method: http.MethodPut, Route: routeArgoSettings,
			Body: plugin.BodyBoth,
			Flags: []plugin.CLIFlag{
				clusterFlag(),
				bodyFlag("url", "serverUrl", "Argo CD server URL (https)"),
				bodyFlag("default-via", "defaultSyncVia", "argocd or kubernetes"),
			},
			Needs: "kubernetes.clusters.manage", Risk: plugin.RiskSafe,
			Short: "Save the Argo CD API connection of a cluster",
			// A token on a command line lands in the shell history, so it and the CA arrive
			// through --data, from a file or from stdin with "-".
			Long:    "Pass apiToken and caCert in the JSON given with --data <file> (or - for stdin), never as flags. An absent field is left alone; an empty string clears it.",
			Example: "mcharbor k8s argocd connection set --url https://argocd.example.com --data ./argocd.json",
		},
		{
			Path: []string{"argocd", "connection", "rm"}, Kind: plugin.CLIAction, Method: http.MethodDelete, Route: routeArgoSettings,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.clusters.manage", Risk: plugin.RiskDisruptive,
			Short: "Remove the Argo CD API connection of a cluster",
			Long:  "Deletes the stored token and CA. Syncs through Argo CD's API and the diff stop working until a connection is set again.",
		},
		{
			Path: []string{"flux", "list"}, Kind: plugin.CLIList, Method: http.MethodGet, Route: routeFlux,
			Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				{Header: "KIND", Path: "kind"}, {Header: "NAMESPACE", Path: "namespace"}, {Header: "NAME", Path: "name"},
				{Header: "READY", Path: "ready"}, {Header: "SUSPENDED", Path: "suspended"},
				{Header: "REVISION", Path: "lastAppliedRevision"}, {Header: "DRIFT", Path: "driftReasons"},
			},
			Short:   "List Flux Kustomizations and HelmReleases",
			Example: "mcharbor k8s flux list --cluster c8f2k1",
		},
		fluxAction("reconcile", "Reconcile a Flux object now", plugin.RiskSafe, fluxArgs),
		fluxAction("suspend", "Suspend a Flux object", plugin.RiskDisruptive, fluxArgs),
		fluxAction("resume", "Resume a suspended Flux object", plugin.RiskSafe, fluxArgs),
	}
}

// fluxAction is one of the three Flux verbs; kind is kustomizations or helmreleases.
func fluxAction(verb, short string, risk plugin.CLIRisk, args []string) plugin.CLICommand {
	cmd := plugin.CLICommand{
		Path: []string{"flux", verb}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routeFluxObject + "/" + verb, Args: args,
		Flags: []plugin.CLIFlag{clusterFlag()}, Needs: "kubernetes.gitops.manage", Risk: risk,
		Short:   short,
		Example: "mcharbor k8s flux " + verb + " kustomizations flux-system apps",
	}
	if verb == "suspend" {
		cmd.Long = "A suspended object stops reconciling, which hides drift until it is resumed."
	}
	return cmd
}

const (
	routePolicies = "/api/kubernetes/policies"
)

// policyCommands is the policy pack command set, one command per route.
func policyCommands() []plugin.CLICommand {
	checkColumns := []plugin.CLIColumn{
		{Header: "TARGET", Path: "target"}, {Header: "VERSION", Path: "version"},
		{Header: "CNI UNKNOWN", Path: "cniUnknown"}, {Header: "TRUNCATED", Path: "truncated"},
		{Header: "CHECKED", Path: "checkedAt", Format: "age"},
	}
	targetFlag := plugin.CLIFlag{Name: "target", Type: plugin.FlagString, Target: plugin.TargetQuery, Field: "target", Help: "baseline or restricted"}
	packFlags := []plugin.CLIFlag{
		clusterFlag(),
		{Name: "namespace", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "namespace", Required: true, Help: "namespace to change"},
		{Name: "pack", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "pack", Required: true, Help: "pack key; see `policy packs`"},
	}
	return []plugin.CLICommand{
		{
			Path: []string{"policy", "check"}, Kind: plugin.CLIGet, Method: http.MethodGet, Route: routePolicies,
			Flags: []plugin.CLIFlag{clusterFlag(), targetFlag}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: checkColumns,
			Short:   "Summarise the policy check of a cluster",
			Long:    "Prints the check's header, including whether the CNI plugin could be identified (a NetworkPolicy needs one that enforces it). `policy namespace list` shows one row per namespace.",
			Example: "mcharbor k8s policy check --target restricted",
		},
		{
			Path: []string{"policy", "namespace", "list"}, Kind: plugin.CLIList, Method: http.MethodGet, Route: routePolicies,
			Flags: []plugin.CLIFlag{clusterFlag(), targetFlag}, Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				{Header: "NAMESPACE", Path: "name"}, {Header: "ENFORCE", Path: "labels.enforce"},
				{Header: "AUDIT", Path: "labels.audit"}, {Header: "WARN", Path: "labels.warn"},
				{Header: "PODS", Path: "pods"}, {Header: "FITS", Path: "level"},
				{Header: "INGRESS DENY", Path: "coverage.ingressDefaultDeny"}, {Header: "EGRESS DENY", Path: "coverage.egressDefaultDeny"},
				{Header: "PACKS", Path: "packs"}, {Header: "DRIFT", Path: "drift"},
			},
			Short:   "List every namespace with its Pod Security levels, coverage, packs and drift",
			Example: "mcharbor k8s policy namespace list --target baseline",
		},
		{
			Path: []string{"policy", "packs"}, Kind: plugin.CLIList, Method: http.MethodGet, Route: routePolicies + "/packs",
			Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Columns: []plugin.CLIColumn{
				{Header: "PACK", Path: "key"}, {Header: "KIND", Path: "kind"}, {Header: "RECOMMENDED", Path: "recommended"},
				{Header: "ENFORCES", Path: "enforces"}, {Header: "DENIES", Path: "denies"}, {Header: "PARAMS", Path: "params"},
			},
			Short: "List the policy packs that can be applied",
		},
		{
			Path: []string{"policy", "preview"}, Kind: plugin.CLIGet, Method: http.MethodPost, Route: routePolicies + "/preview",
			Body: plugin.BodyBoth,
			Flags: append(append([]plugin.CLIFlag{}, packFlags...),
				bodyFlag("label-key", "params.namespaceLabelKey", "namespace label key, for the allow-from-namespace pack"),
				bodyFlag("label-value", "params.namespaceLabelValue", "namespace label value, for the allow-from-namespace pack"),
			),
			Needs: "kubernetes.view", Risk: plugin.RiskSafe,
			Short: "Dry-run a policy pack and print what apply would do",
			Long: "Changes nothing. The response lists the API server's warnings, the pods that would violate the level and a token; " +
				"`policy apply` needs that token as --preview-token.",
			Example: "mcharbor k8s policy preview --namespace shop --pack pss-restricted -o json",
		},
		{
			Path: []string{"policy", "apply"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routePolicies + "/apply",
			Body: plugin.BodyBoth,
			Flags: append(append([]plugin.CLIFlag{}, packFlags...),
				bodyFlag("preview-token", "previewToken", "token from `policy preview`; apply is refused if the namespace moved since"),
				bodyFlag("label-key", "params.namespaceLabelKey", "namespace label key, for the allow-from-namespace pack"),
				bodyFlag("label-value", "params.namespaceLabelValue", "namespace label value, for the allow-from-namespace pack"),
				plugin.CLIFlag{Name: "acknowledge-violations", Type: plugin.FlagBool, Target: plugin.TargetBody, Field: "acknowledgeViolations", Help: "enforce even though pods violate the level"},
				bodyFlag("confirm-namespace", "confirmNamespace", "the namespace again; required with --acknowledge-violations and for default-deny packs"),
			),
			Needs: "kubernetes.policy.manage", Risk: plugin.RiskDisruptive,
			Short: "Apply a policy pack to a namespace",
			Long: "Run `policy preview` first and pass its token. Enforcing a level over violating pods, and every default-deny pack, " +
				"also need --acknowledge-violations and --confirm-namespace equal to the namespace; the server checks both.",
			Example: "mcharbor k8s policy apply --namespace shop --pack pss-baseline --preview-token T --yes",
		},
		{
			Path: []string{"policy", "revert"}, Kind: plugin.CLIAction, Method: http.MethodPost, Route: routePolicies + "/revert",
			Body: plugin.BodyFlags,
			Flags: []plugin.CLIFlag{
				clusterFlag(),
				{Name: "namespace", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "namespace", Required: true, Help: "namespace to change"},
				{Name: "kind", Type: plugin.FlagString, Target: plugin.TargetBody, Field: "kind", Required: true, Help: "pss or netpol"},
				bodyFlag("pack", "pack", "one network pack to remove; empty removes them all"),
			},
			Needs: "kubernetes.policy.manage", Risk: plugin.RiskDisruptive,
			Short:   "Remove a policy pack from a namespace",
			Long:    "Restores the namespace's Pod Security labels or deletes the McHarbor-labelled NetworkPolicies of the pack, which can lower protection.",
			Example: "mcharbor k8s policy revert --namespace shop --kind netpol --yes",
		},
	}
}
