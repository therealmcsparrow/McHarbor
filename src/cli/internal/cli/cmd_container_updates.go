// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"

	"github.com/spf13/cobra"
)

// updateIDPattern bounds a policy or history id before it becomes a path segment.
var updateIDPattern = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// scanGates is the closed set the server accepts for --scan-gate.
var scanGates = map[string]bool{"off": true, "no_new_critical": true, "no_new_high": true}

// strategies is the closed set the server accepts for --strategy.
var strategies = map[string]bool{"latest": true, "digest": true, "semver": true}

// containerUpdatesCommand is `mcharbor container updates`: the image update
// policies, their safety gates, their history and the runner's master switch.
// Reading needs updates.view; everything else needs updates.manage.
func containerUpdatesCommand(g *globals) *cobra.Command {
	up := &cobra.Command{
		Use:     "updates",
		Aliases: []string{"update-policies"},
		Short:   "Image update policies: list, run, safety gates, history, override",
		Long: "Policies pull new images for the containers they match and recreate them on a\n" +
			"schedule. Nothing runs on a schedule until the runner is switched on; `run` starts\n" +
			"one policy at once regardless. A policy can hold a new image back for a number of\n" +
			"hours and refuse one whose scan adds vulnerabilities; `apply` installs an update\n" +
			"such a gate held back.",
	}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "The update policies and their gates", Args: cobra.NoArgs,
		Example: "  mcharbor container updates list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "updatesList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/updates", url.Values{"perPage": {"1000"}}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "NAME", Path: "name"},
				{Header: "ENABLED", Path: "enabled"},
				{Header: "SCHEDULE", Path: "schedule"},
				{Header: "CONTAINERS", Path: "containerMatch"},
				{Header: "IMAGES", Path: "imageMatch"},
				{Header: "HOLD (H)", Path: "minImageAgeHours"},
				{Header: "SCAN GATE", Path: "scanGate"},
				{Header: "ROLLBACK", Path: "rollbackOnUnhealthy"},
				{Header: "HEALTH (S)", Path: "healthTimeoutSeconds"},
				{Header: "SETTLE (S)", Path: "settleSeconds"},
				{Header: "LAST RUN", Path: "lastRunAt", Format: age},
				{Header: "STATUS", Path: "lastRunStatus"},
			})
		},
	}

	set := &cobra.Command{
		Use: "set <policy-id>", Short: "Change a policy's hold time, vulnerability gate, strategy or rollback", Args: cobra.ExactArgs(1),
		Long: "Sends only the flags you pass. --min-age is the hours a new image is held after\n" +
			"McHarbor first sees it (0 to 720); --scan-gate is off, no_new_critical or\n" +
			"no_new_high. A failed scan holds the update back as well. --rollback on keeps the\n" +
			"old container until the new one reports healthy (or, with no healthcheck, stays\n" +
			"running for --settle seconds) within --health-timeout seconds, and restores it if not.",
		Example: "  mcharbor container updates set d4kq2 --min-age 24 --scan-gate no_new_critical\n" +
			"  mcharbor container updates set d4kq2 --rollback on --health-timeout 300 --settle 60",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			body := map[string]any{}
			if cmd.Flags().Changed("min-age") {
				hours, err := cmd.Flags().GetInt("min-age")
				if err != nil {
					return err
				}
				if hours < 0 || hours > 720 {
					return usageError("--min-age must be between 0 and 720 hours")
				}
				body["minImageAgeHours"] = hours
			}
			if cmd.Flags().Changed("scan-gate") {
				gate, err := cmd.Flags().GetString("scan-gate")
				if err != nil {
					return err
				}
				if !scanGates[gate] {
					return usageError("--scan-gate must be off, no_new_critical or no_new_high")
				}
				body["scanGate"] = gate
			}
			if cmd.Flags().Changed("strategy") {
				strategy, err := cmd.Flags().GetString("strategy")
				if err != nil {
					return err
				}
				if !strategies[strategy] {
					return usageError("--strategy must be latest, digest or semver")
				}
				body["strategy"] = strategy
			}
			if err := rollbackFlags(cmd, body); err != nil {
				return err
			}
			if len(body) == 0 {
				return usageError("nothing to change: pass --min-age, --scan-gate, --strategy, --rollback, --health-timeout or --settle")
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "updatesUpdate", Reversible, "update", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/updates/"+id, nil, payload)
			})
		},
	}
	set.Flags().Int("min-age", 0, "hours a new image is held before it is applied (0 to 720)")
	set.Flags().String("scan-gate", "", "off, no_new_critical or no_new_high")
	set.Flags().String("strategy", "", "latest or digest follow new builds of the tag; semver also moves to the newest tag of the same major")
	set.Flags().String("rollback", "", "on or off: restore the old container when the new one fails its health check")
	set.Flags().Int("health-timeout", 0, "seconds the new container has to report healthy (10 to 900)")
	set.Flags().Int("settle", 0, "seconds a container without a healthcheck must stay running (1 to 600)")

	runNow := &cobra.Command{
		Use: "run <policy-id>", Short: "Run a policy now (disruptive: recreates matching containers)", Args: cobra.ExactArgs(1),
		Long: "Starts the run and returns; the master switch does not apply to a run you start.\n" +
			"Read the outcome with `history`. Asks unless --yes.",
		Example: "  mcharbor container updates run d4kq2 --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "updatesRunNow", Disruptive, "run", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/updates/"+id+"/run", nil, []byte("{}"))
			})
		},
	}

	history := &cobra.Command{
		Use: "history <policy-id>", Short: "What a policy updated, held back or failed on", Args: cobra.ExactArgs(1),
		Example: "  mcharbor container updates history d4kq2\n  mcharbor container updates history d4kq2 -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runList(cmd, "updatesHistory", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/updates/"+id+"/history", url.Values{"perPage": {"100"}}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "WHEN", Path: "executedAt", Format: age},
				{Header: "ENV", Path: "detail.envName"},
				{Header: "CONTAINER", Path: "container"},
				{Header: "STATUS", Path: "status"},
				{Header: "REASON", Path: "detail.reason"},
				{Header: "HELD UNTIL", Path: "detail.until"},
				{Header: "NEW IMAGE", Path: "newImage"},
				{Header: "ERROR", Path: "message"},
			})
		},
	}

	apply := &cobra.Command{
		Use: "apply <policy-id> <history-id>", Short: "Install an update a gate held back (disruptive)", Args: cobra.ExactArgs(2),
		Long: "Applies the newest image of the held-back row's container past every gate, and\n" +
			"is audited at warning. Only a row with status skipped qualifies. Asks unless --yes.",
		Example: "  mcharbor container updates apply d4kq2 d4m71 --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			historyID, err := updateIDArg(args[1])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "updatesApplyOverride", Disruptive, "apply", historyID, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/updates/"+id+"/history/"+historyID+"/apply", nil, []byte("{}"))
			})
		},
	}

	runner := &cobra.Command{
		Use: "runner [on|off]", Short: "Show or switch scheduled policy runs", Args: cobra.MaximumNArgs(1),
		Long: "With no argument, shows whether policies run on their schedule. `on` lets every\n" +
			"enabled policy replace containers on its schedule and asks unless --yes.",
		Example: "  mcharbor container updates runner\n  mcharbor container updates runner on --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return g.runGet(cmd, "updatesGetRunner", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawGet(ctx, "/api/updates/runner", url.Values{}, map[string]string{"Accept": jsonContent})
				}, []Column{{Header: "ENABLED", Path: "enabled"}, {Header: "ATTACHED", Path: "attached"}})
			}
			var enabled bool
			risk := Reversible
			switch args[0] {
			case "on":
				enabled, risk = true, Disruptive
			case "off":
			default:
				return usageError("give on or off, not %q", args[0])
			}
			payload, err := json.Marshal(map[string]bool{"enabled": enabled})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "updatesPutRunner", risk, "switch", "scheduled updates "+args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/updates/runner", nil, payload)
			})
		},
	}

	up.AddCommand(list, set, runNow, history, apply, runner, updateWebhookCommand(g))
	return up
}

// rollbackFlags adds the health-wait flags the caller passed to body, checking each
// against the bounds the server enforces; settle against the timeout is the server's call.
func rollbackFlags(cmd *cobra.Command, body map[string]any) error {
	if cmd.Flags().Changed("rollback") {
		v, err := cmd.Flags().GetString("rollback")
		if err != nil {
			return err
		}
		switch v {
		case "on":
			body["rollbackOnUnhealthy"] = true
		case "off":
			body["rollbackOnUnhealthy"] = false
		default:
			return usageError("--rollback must be on or off")
		}
	}
	if cmd.Flags().Changed("health-timeout") {
		v, err := cmd.Flags().GetInt("health-timeout")
		if err != nil {
			return err
		}
		if v < 10 || v > 900 {
			return usageError("--health-timeout must be between 10 and 900 seconds")
		}
		body["healthTimeoutSeconds"] = v
	}
	if cmd.Flags().Changed("settle") {
		v, err := cmd.Flags().GetInt("settle")
		if err != nil {
			return err
		}
		if v < 1 || v > 600 {
			return usageError("--settle must be between 1 and 600 seconds")
		}
		body["settleSeconds"] = v
	}
	return nil
}

func updateIDArg(raw string) (string, error) {
	if !updateIDPattern.MatchString(raw) {
		return "", usageError("%q is not a McHarbor id", raw)
	}
	return raw, nil
}

// webhookKinds is the closed set the server accepts for --kind.
var webhookKinds = map[string]bool{"generic": true, "dockerhub": true, "github": true, "harbor": true}

var webhookColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "NAME", Path: "name"},
	{Header: "KIND", Path: "kind"},
	{Header: "PATH", Path: "path"},
	{Header: "SECRET", Path: "secret"},
}

// updateWebhookCommand is `mcharbor container updates webhook`: the registry
// endpoints that queue a check when an image is pushed. Listing needs
// updates.view; create, rotate and delete need updates.manage. The secret is
// printed once, by create and rotate, and the server cannot show it again.
func updateWebhookCommand(g *globals) *cobra.Command {
	wh := &cobra.Command{
		Use:   "webhook",
		Short: "Registry webhooks that queue an update check on an image push",
		Long: "A webhook is a URL a registry calls when an image is pushed. McHarbor checks the\n" +
			"policies whose containers use that image, so the schedule is only the fallback.\n" +
			"Create and rotate print the secret once; it cannot be read again.",
	}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "The registry webhooks", Args: cobra.NoArgs,
		Example: "  mcharbor container updates webhook list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "updatesListWebhooks", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/updates/webhooks", url.Values{}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "NAME", Path: "name"},
				{Header: "KIND", Path: "kind"},
				{Header: "PATH", Path: "path"},
				{Header: "LAST DELIVERY", Path: "lastDeliveryAt", Format: age},
				{Header: "STATUS", Path: "lastDeliveryStatus"},
			})
		},
	}

	create := &cobra.Command{
		Use: "create <name>", Short: "Create a webhook and print its secret once", Args: cobra.ExactArgs(1),
		Long: "--kind is generic (HMAC-SHA256 over \"<X-Mcharbor-Timestamp>.<body>\" in X-Mcharbor-Signature), dockerhub (the secret is the\n" +
			"?token= of the URL), github (GHCR package events) or harbor (Authorization header).",
		Example: "  mcharbor container updates webhook create registry --kind github",
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := cmd.Flags().GetString("kind")
			if err != nil {
				return err
			}
			if !webhookKinds[kind] {
				return usageError("--kind must be generic, dockerhub, github or harbor")
			}
			policies, err := cmd.Flags().GetStringArray("policy")
			if err != nil {
				return err
			}
			envs, err := cmd.Flags().GetStringArray("env-scope")
			if err != nil {
				return err
			}
			payload, err := json.Marshal(map[string]any{"name": args[0], "kind": kind, "policyIds": policies, "environmentIds": envs})
			if err != nil {
				return err
			}
			return g.runGet(cmd, "updatesCreateWebhook", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/updates/webhooks", nil, payload)
			}, webhookColumns)
		},
	}
	create.Flags().String("kind", "generic", "generic, dockerhub, github or harbor")
	create.Flags().StringArray("policy", nil, "limit the webhook to this update policy id; repeat for more")
	create.Flags().StringArray("env-scope", nil, "limit the webhook to this environment id; repeat for more")

	scope := &cobra.Command{
		Use: "scope <webhook-id>", Short: "Limit a webhook to update policies and environments", Args: cobra.ExactArgs(1),
		Long: "Replaces the webhook's scope: only the named policies run and only the named environments are\n" +
			"checked. With no --policy or --env-scope the limit is lifted on that axis.",
		Example: "  mcharbor container updates webhook scope d4kq2 --policy p1 --env-scope e1",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			policies, err := cmd.Flags().GetStringArray("policy")
			if err != nil {
				return err
			}
			envs, err := cmd.Flags().GetStringArray("env-scope")
			if err != nil {
				return err
			}
			payload, err := json.Marshal(map[string]any{"policyIds": policies, "environmentIds": envs})
			if err != nil {
				return err
			}
			return g.runGet(cmd, "updatesScopeWebhook", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/updates/webhooks/"+id+"/scope", nil, payload)
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "NAME", Path: "name"},
				{Header: "POLICIES", Path: "policyIds"},
				{Header: "ENVIRONMENTS", Path: "environmentIds"},
			})
		},
	}
	scope.Flags().StringArray("policy", nil, "update policy id the webhook may run; repeat for more")
	scope.Flags().StringArray("env-scope", nil, "environment id the webhook may check; repeat for more")

	rotate := &cobra.Command{
		Use: "rotate <webhook-id>", Short: "Replace a webhook's secret (the old one stops working)", Args: cobra.ExactArgs(1),
		Long:    "Deliveries signed with the old secret are refused until the registry is updated. Asks unless --yes.",
		Example: "  mcharbor container updates webhook rotate d4kq2 --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			if err := g.confirm(Disruptive, "rotate", id); err != nil {
				return err
			}
			return g.runGet(cmd, "updatesRotateWebhook", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/updates/webhooks/"+id+"/rotate", nil, []byte("{}"))
			}, webhookColumns)
		},
	}

	del := &cobra.Command{
		Use: "delete <webhook-id>", Short: "Delete a webhook", Args: cobra.ExactArgs(1),
		Long:    "The URL stops working. Irreversible: name the id with --confirm, or type it at the prompt.",
		Example: "  mcharbor container updates webhook delete d4kq2 --confirm d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := updateIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "updatesDeleteWebhook", Irreversible, "delete", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/updates/webhooks/"+id, nil, nil)
			})
		},
	}

	wh.AddCommand(list, create, scope, rotate, del)
	return wh
}
