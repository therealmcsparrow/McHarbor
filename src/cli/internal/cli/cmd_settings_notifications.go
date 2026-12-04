// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/spf13/cobra"
)

// notificationItemPattern bounds an item key (area.action) before it is sent.
var notificationItemPattern = regexp.MustCompile(`^[a-z_]{1,40}\.[a-z_]{1,40}$`)

// notificationItemCommand is `settings notifications`: the in-app notification
// policy (what reaches everyone's bell) and the caller's own preferences.
// Policy reads need settings.view and writes settings.manage; preferences act on
// the caller's own account and need no permission beyond the session or key.
func notificationItemCommand(g *globals) *cobra.Command {
	n := &cobra.Command{
		Use:   "notifications",
		Short: "In-app notification items: the policy for everyone and your own preferences",
		Long: "An item is an area and an action, written area.action (containers.started,\n" +
			"alerts.fired). The policy turns an item on or off for everyone and says whether\n" +
			"users may change it; it only means something while the item is on. Preferences are\n" +
			"your own choices and are refused for an item the policy turned off or locked.\n" +
			"Hidden items keep their history and return when turned on again.",
	}
	policy := &cobra.Command{Use: "policy", Short: "The policy for everyone (settings.view / settings.manage)"}
	policy.AddCommand(notificationList(g, "notificationsPolicyList", "/api/notifications/policy", []Column{
		{Header: "ITEM", Path: "key"},
		{Header: "ON", Path: "enabled"},
		{Header: "USERS MAY CHANGE", Path: "userChangeable"},
	}))
	policy.AddCommand(notificationPolicySet(g))
	prefs := &cobra.Command{Use: "prefs", Aliases: []string{"preferences"}, Short: "Your own choices, where the policy allows them"}
	prefs.AddCommand(notificationList(g, "notificationsPrefsList", "/api/profile/notification-preferences", []Column{
		{Header: "ITEM", Path: "key"},
		{Header: "SHOWN", Path: "enabled"},
		{Header: "POLICY ON", Path: "policyEnabled"},
		{Header: "YOU MAY CHANGE", Path: "changeable"},
	}))
	prefs.AddCommand(notificationPrefsSet(g))
	n.AddCommand(policy, prefs)
	return n
}

// flattenNotificationAreas turns {areas:[{key,items:[...]}]} into the item rows.
func flattenNotificationAreas(v any) []map[string]any {
	root, _ := v.(map[string]any)
	areas, _ := root["areas"].([]any)
	var rows []map[string]any
	for _, a := range areas {
		area, _ := a.(map[string]any)
		rows = append(rows, listItems(area["items"])...)
	}
	return rows
}

func notificationList(g *globals, op, path string, cols []Column) *cobra.Command {
	return &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List every item", Args: cobra.NoArgs,
		Example: "  mcharbor settings notifications " + map[bool]string{true: "policy", false: "prefs"}[op == "notificationsPolicyList"] + " list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, op, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, path, nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			return p.List(flattenNotificationAreas(v), cols)
		},
	}
}

func notificationItemArg(arg string) (string, error) {
	if !notificationItemPattern.MatchString(arg) {
		return "", usageError("item must look like area.action, for example containers.started")
	}
	return arg, nil
}

func notificationPolicySet(g *globals) *cobra.Command {
	set := &cobra.Command{
		Use: "set <item>", Short: "Turn an item on or off for everyone, and say whether users may change it", Args: cobra.ExactArgs(1),
		Long: "Pass --on or --off, and --user-changeable or --locked. --user-changeable and --locked\n" +
			"are ignored while the item is off. A flag you leave out keeps the item's current value.",
		Example: "  mcharbor settings notifications policy set containers.deleted --off\n  mcharbor settings notifications policy set alerts.fired --on --locked",
		RunE: func(cmd *cobra.Command, args []string) error {
			item, err := notificationItemArg(args[0])
			if err != nil {
				return err
			}
			on := boolFlag(cmd, "on")
			off := boolFlag(cmd, "off")
			changeable := boolFlag(cmd, "user-changeable")
			locked := boolFlag(cmd, "locked")
			if on && off || changeable && locked {
				return usageError("--on and --off, and --user-changeable and --locked, exclude each other")
			}
			if !on && !off && !changeable && !locked {
				return usageError("nothing to change: pass --on, --off, --user-changeable or --locked")
			}
			enabled := on
			if !on && !off {
				current, err := g.fetch(cmd, "notificationsPolicyList", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawGet(ctx, "/api/notifications/policy", nil, map[string]string{"Accept": jsonContent})
				})
				if err != nil {
					return err
				}
				found := false
				for _, row := range flattenNotificationAreas(current) {
					if row["key"] == item {
						enabled, _ = row["enabled"].(bool)
						found = true
					}
				}
				if !found {
					return usageError("unknown item %q: see `settings notifications policy list`", item)
				}
			}
			entry := map[string]any{"item": item, "enabled": enabled}
			if changeable || locked {
				entry["userChangeable"] = changeable
			}
			payload, err := json.Marshal(map[string]any{"items": []any{entry}})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "notificationsPolicyUpdate", Reversible, "update", item, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/notifications/policy", nil, payload)
			})
		},
	}
	set.Flags().Bool("on", false, "show the item in everyone's bell")
	set.Flags().Bool("off", false, "hide the item for everyone")
	set.Flags().Bool("user-changeable", false, "let each user hide the item for themselves")
	set.Flags().Bool("locked", false, "keep the item on for everyone, whatever a user chose")
	return set
}

func notificationPrefsSet(g *globals) *cobra.Command {
	set := &cobra.Command{
		Use: "set <item>", Short: "Show or hide an item in your own bell", Args: cobra.ExactArgs(1),
		Long:    "Refused for an item the policy turned off for everyone or locked.",
		Example: "  mcharbor settings notifications prefs set containers.started --off",
		RunE: func(cmd *cobra.Command, args []string) error {
			item, err := notificationItemArg(args[0])
			if err != nil {
				return err
			}
			on := boolFlag(cmd, "on")
			off := boolFlag(cmd, "off")
			if on == off {
				return usageError("pass exactly one of --on or --off")
			}
			payload, err := json.Marshal(map[string]any{"items": []any{map[string]any{"item": item, "enabled": on}}})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "notificationsPrefsUpdate", Reversible, "update", item, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/profile/notification-preferences", nil, payload)
			})
		},
	}
	set.Flags().Bool("on", false, "show the item in your bell")
	set.Flags().Bool("off", false, "hide the item from your bell")
	return set
}

// boolFlag reads a bool flag the command itself defined; a missing flag is a
// programming error and reads as false.
func boolFlag(cmd *cobra.Command, name string) bool {
	v, err := cmd.Flags().GetBool(name)
	if err != nil {
		return false
	}
	return v
}
