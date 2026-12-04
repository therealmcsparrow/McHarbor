// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/spf13/cobra"
)

// envIDPattern bounds an environment id before it becomes a path segment.
var envIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func maintenanceEnvArg(raw string) (string, error) {
	if !envIDPattern.MatchString(raw) {
		return "", usageError("the environment must be its id")
	}
	return raw, nil
}

// parseUntil reads --until as an RFC 3339 time or as a duration from now ("90m", "4h").
func parseUntil(raw string, now time.Time) (string, error) {
	if raw == "" {
		return "", nil
	}
	if d, err := time.ParseDuration(raw); err == nil {
		if d <= 0 {
			return "", usageError("--until must be in the future")
		}
		return now.Add(d).UTC().Format(time.RFC3339), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || !t.After(now) {
		return "", usageError("--until must be a future RFC 3339 time (2026-12-03T02:00:00Z) or a duration (90m, 4h)")
	}
	return t.UTC().Format(time.RFC3339), nil
}

var maintenanceColumns = []Column{
	{Header: "Environment", Path: "environmentName"}, {Header: "Reason", Path: "reason"},
	{Header: "Until", Path: "until"}, {Header: "Source", Path: "source"}, {Header: "Drain", Path: "drain"},
	{Header: "Started by", Path: "startedBy"}, {Header: "Started", Path: "startedAt", Format: age},
}

// envMaintenanceCommand is `mcharbor env maintenance`: put an environment into or out of
// maintenance, which pauses its alerts, auto-heal and container update policies. Changing it
// needs environments.maintenance on that environment; reading needs environments.view.
func envMaintenanceCommand(g *globals) *cobra.Command {
	m := &cobra.Command{
		Use:   "maintenance",
		Short: "Maintenance mode: pause alerts, auto-heal and update policies for an environment",
		Long: "While an environment is in maintenance its alerts are suppressed, auto-heal stops\n" +
			"restarting its containers and container update policies skip it. --drain first asks\n" +
			"every installed plugin that can (VMs, Swarm services) to move its workloads away and\n" +
			"prints what moved and what could not. --until ends maintenance by itself.",
	}

	on := &cobra.Command{
		Use: "on <env-id>", Short: "Put an environment into maintenance", Args: cobra.ExactArgs(1),
		Example: "  mcharbor env maintenance on k3x9 --reason \"kernel update\" --until 2h\n  mcharbor env maintenance on k3x9 --drain --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			reason, err := cmd.Flags().GetString("reason")
			if err != nil {
				return err
			}
			rawUntil, err := cmd.Flags().GetString("until")
			if err != nil {
				return err
			}
			drain, err := cmd.Flags().GetBool("drain")
			if err != nil {
				return err
			}
			until, err := parseUntil(rawUntil, time.Now())
			if err != nil {
				return err
			}
			payload, err := json.Marshal(map[string]any{"reason": reason, "until": until, "drain": drain})
			if err != nil {
				return err
			}
			risk := Reversible
			if drain {
				risk = Disruptive
			}
			return g.runAction(cmd, "maintenanceEnter", risk, "put into maintenance", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/maintenance/"+id, nil, payload)
			})
		},
	}
	on.Flags().String("reason", "", "why the environment is in maintenance (shown to everyone and put on the change ticket)")
	on.Flags().String("until", "", "end maintenance by itself: an RFC 3339 time or a duration such as 90m or 4h")
	on.Flags().Bool("drain", false, "first move VMs and services off the host through the installed plugins (asks unless --yes)")

	off := &cobra.Command{
		Use: "off <env-id>", Short: "Take an environment out of maintenance", Args: cobra.ExactArgs(1),
		Example: "  mcharbor env maintenance off k3x9",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "maintenanceExit", Reversible, "take out of maintenance", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/maintenance/"+id, nil, nil)
			})
		},
	}

	show := &cobra.Command{
		Use: "show <env-id>", Short: "Show whether an environment is in maintenance", Args: cobra.ExactArgs(1),
		Example: "  mcharbor env maintenance show k3x9 -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "maintenanceGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/maintenance/"+id, nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			if v == nil {
				if p.format == "table" {
					p.Message("%s: not in maintenance", id)
					return nil
				}
				return p.Object(map[string]any{"environmentId": id, "inMaintenance": false}, nil)
			}
			return p.Object(v, maintenanceColumns)
		},
	}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "Every environment currently in maintenance", Args: cobra.NoArgs,
		Example: "  mcharbor env maintenance list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "maintenanceList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/maintenance", url.Values{}, map[string]string{"Accept": jsonContent})
			}, maintenanceColumns)
		},
	}

	plan := &cobra.Command{
		Use: "plan <env-id>", Short: "Preview what --drain would move", Args: cobra.ExactArgs(1),
		Example: "  mcharbor env maintenance plan k3x9 -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "maintenanceDrainPlan", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/maintenance/"+id+"/drain-plan", nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			return p.Object(v, nil)
		},
	}

	history := &cobra.Command{
		Use: "history", Short: "Past and current maintenance periods, newest first", Args: cobra.NoArgs,
		Example: "  mcharbor env maintenance history --from 2026-11-01T00:00:00Z\n  mcharbor env maintenance history --env k3x9 -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			query := url.Values{}
			for _, name := range []string{"from", "to"} {
				raw, err := cmd.Flags().GetString(name)
				if err != nil {
					return err
				}
				if raw == "" {
					continue
				}
				if _, err := time.Parse(time.RFC3339, raw); err != nil {
					return fmt.Errorf("--%s must be an RFC 3339 time such as 2026-11-01T00:00:00Z", name)
				}
				query.Set(name, raw)
			}
			return g.runList(cmd, "maintenanceHistory", func(ctx context.Context, a *API) (*http.Response, error) {
				if env := a.target.Env; env != "" {
					query.Set("env", env)
				}
				return a.rawGet(ctx, "/api/maintenance/history", query, map[string]string{"Accept": jsonContent})
			}, maintenanceHistoryColumns)
		},
	}
	history.Flags().String("from", "", "only periods still running at or after this RFC 3339 time")
	history.Flags().String("to", "", "only periods that started at or before this RFC 3339 time")

	m.AddCommand(on, off, show, list, plan, history)
	return m
}

// maintenanceHistoryColumns shows a period's own outcome next to who started and ended it,
// because the drain counts are what a post-incident review asks about first.
var maintenanceHistoryColumns = []Column{
	{Header: "Environment", Path: "environmentName"}, {Header: "Reason", Path: "reason"},
	{Header: "Source", Path: "source"}, {Header: "Started by", Path: "startedBy"},
	{Header: "Started", Path: "startedAt", Format: age}, {Header: "Ended", Path: "endedAt", Format: age},
	{Header: "Ended by", Path: "endedBy"}, {Header: "Drained", Path: "drained"},
	{Header: "Moved", Path: "moved"}, {Header: "Failed", Path: "failed"},
}
