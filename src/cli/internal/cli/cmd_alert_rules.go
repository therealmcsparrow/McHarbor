// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

// alertRuleColumns is the table shared by `alert list` and `alert get`.
var alertRuleColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "NAME", Path: "name"},
	{Header: "SEVERITY", Path: "severity"},
	{Header: "SOURCE", Path: "sourceType"},
	{Header: "CONDITION", Path: "conditionKey"},
	{Header: "OPERATOR", Path: "condition.operator"},
	{Header: "THRESHOLD", Path: "condition.threshold"},
	{Header: "UNIT", Path: "condition.unit"},
	{Header: "ENABLED", Path: "enabled"},
	{Header: "ENVIRONMENTS", Path: "environmentIds"},
}

// alertIDArg validates an alert id before it becomes a path segment.
func alertIDArg(raw string) (string, error) {
	if !alertIDPattern.MatchString(raw) {
		return "", usageError("alert id must be 1-128 characters of letters, digits, '.', ':', '_' or '-'")
	}
	return raw, nil
}

// fetchAlertRule reads one rule. The API has no single-rule route, so it pages
// the list and selects by id; a missing id is reported as not found.
func (g *globals) fetchAlertRule(cmd *cobra.Command, id string) (map[string]any, error) {
	v, err := g.fetch(cmd, "alertsList", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, "/api/alerts", url.Values{"perPage": {"1000"}}, map[string]string{"Accept": jsonContent})
	})
	if err != nil {
		return nil, err
	}
	for _, row := range listItems(v) {
		if rowID, _ := row["id"].(string); rowID == id {
			return row, nil
		}
	}
	return nil, usageError("no alert rule with id %s", id)
}

// updateAlertRule sends a partial update to one rule.
func (g *globals) updateAlertRule(cmd *cobra.Command, id, action string, body map[string]any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return g.runAction(cmd, "alertsUpdate", Reversible, action, id, func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPut, "/api/alerts/"+url.PathEscape(id), nil, payload)
	})
}

// addAlertRuleCommands registers the rule commands under `mcharbor alert`.
// Reads need alerts.view, changes and test-fire alerts.manage, delete alerts.delete.
func addAlertRuleCommands(alert *cobra.Command, g *globals) {
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List alert rules", Args: cobra.NoArgs,
		Example: "  mcharbor alert list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "alertsList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/alerts", url.Values{"perPage": {"1000"}}, map[string]string{"Accept": jsonContent})
			}, alertRuleColumns)
		},
	}

	get := &cobra.Command{
		Use: "get <alert-id>", Short: "Show one alert rule", Args: cobra.ExactArgs(1),
		Example: "  mcharbor alert get 7f3k -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := alertIDArg(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			row, err := g.fetchAlertRule(cmd, id)
			if err != nil {
				return err
			}
			return p.Object(row, alertRuleColumns)
		},
	}

	setThreshold := &cobra.Command{
		Use: "set-threshold <alert-id> <value>", Short: "Change a rule's threshold", Args: cobra.ExactArgs(2),
		Long:    "Replaces only the threshold; the rule's operator, unit, duration and window are kept.",
		Example: "  mcharbor alert set-threshold 7f3k 85",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := alertIDArg(args[0])
			if err != nil {
				return err
			}
			value, err := strconv.ParseFloat(args[1], 64)
			if err != nil {
				return usageError("threshold %q is not a number", args[1])
			}
			// The server replaces the whole condition object, so the current one is
			// read first and only the threshold changes.
			row, err := g.fetchAlertRule(cmd, id)
			if err != nil {
				return err
			}
			cond, _ := row["condition"].(map[string]any)
			if cond == nil {
				cond = map[string]any{}
			}
			cond["threshold"] = value
			return g.updateAlertRule(cmd, id, "update", map[string]any{"condition": cond})
		},
	}

	enable := &cobra.Command{
		Use: "enable <alert-id>", Short: "Enable a rule", Args: cobra.ExactArgs(1),
		Example: "  mcharbor alert enable 7f3k",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := alertIDArg(args[0])
			if err != nil {
				return err
			}
			return g.updateAlertRule(cmd, id, "enable", map[string]any{"enabled": true})
		},
	}

	disable := &cobra.Command{
		Use: "disable <alert-id>", Short: "Disable a rule, for example during maintenance", Args: cobra.ExactArgs(1),
		Example: "  mcharbor alert disable 7f3k",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := alertIDArg(args[0])
			if err != nil {
				return err
			}
			return g.updateAlertRule(cmd, id, "disable", map[string]any{"enabled": false})
		},
	}

	del := &cobra.Command{
		Use: "delete <alert-id>", Aliases: []string{"rm"}, Short: "Delete a rule (irreversible)", Args: cobra.ExactArgs(1),
		Long:    "Removes the rule and stops it firing. Cannot be undone: pass --confirm <alert-id>.",
		Example: "  mcharbor alert delete 7f3k --confirm 7f3k",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := alertIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "alertsDelete", Irreversible, "delete", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/alerts/"+url.PathEscape(id), nil, nil)
			})
		},
	}

	test := &cobra.Command{
		Use: "test <alert-id>", Short: "Send a sample alert through the rule's real destinations", Args: cobra.ExactArgs(1),
		Long:    "Delivers a real message to every destination of the rule, severity filter included. Asks unless --yes.",
		Example: "  mcharbor alert test 7f3k --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := alertIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "alertsTest", Disruptive, "test", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/alerts/"+url.PathEscape(id)+"/test", nil, []byte("{}"))
			})
		},
	}

	history := &cobra.Command{
		Use: "history", Short: "Alert firings and recoveries", Args: cobra.NoArgs,
		Long: "Newest first. --since keeps events at or after an RFC 3339 time; the server has no time\n" +
			"filter, so it is applied to the newest 1000 events.",
		Example: "  mcharbor alert history --state firing --since 2026-12-01T00:00:00Z",
		RunE: func(cmd *cobra.Command, _ []string) error {
			q := url.Values{"perPage": {"1000"}}
			for _, flag := range []string{"alert", "severity", "state"} {
				if val, err := cmd.Flags().GetString(flag); err != nil {
					return err
				} else if val != "" {
					key := flag
					if flag == "alert" {
						key = "alertId"
					}
					q.Set(key, val)
				}
			}
			var since time.Time
			if raw, err := cmd.Flags().GetString("since"); err != nil {
				return err
			} else if raw != "" {
				if since, err = time.Parse(time.RFC3339, raw); err != nil {
					return usageError("--since must be an RFC 3339 time such as 2026-12-01T00:00:00Z")
				}
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "alertsEvents", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/alerts/events", q, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			rows := listItems(v)
			if !since.IsZero() {
				kept := rows[:0]
				for _, row := range rows {
					at, _ := row["createdAt"].(string)
					// An unparsable timestamp is kept: hiding an event is worse than showing one early.
					if t, perr := time.Parse(time.RFC3339, at); perr != nil || !t.Before(since) {
						kept = append(kept, row)
					}
				}
				rows = kept
			}
			return p.List(rows, []Column{
				{Header: "WHEN", Path: "createdAt", Format: age},
				{Header: "ALERT", Path: "alertName"},
				{Header: "STATE", Path: "state"},
				{Header: "SEVERITY", Path: "severity"},
				{Header: "ENV", Path: "environmentName"},
				{Header: "SUBJECT", Path: "subjectName"},
				{Header: "VALUE", Path: "valueLabel"},
				{Header: "MESSAGE", Path: "message"},
			})
		},
	}
	history.Flags().String("alert", "", "only events of this rule id")
	history.Flags().String("severity", "", "critical, warning or info")
	history.Flags().String("state", "", "firing or resolved")
	history.Flags().String("since", "", "only events at or after this RFC 3339 time")

	alert.AddCommand(list, get, setThreshold, enable, disable, del, test, history)
}
