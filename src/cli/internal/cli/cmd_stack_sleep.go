// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// stackSleepPath is a stack's sleep route; the generated client predates it.
func stackSleepPath(name string) string {
	return "/api/stack-sleep/stacks/" + url.PathEscape(name)
}

// addStackSleepCommands adds `stack sleep get|set|wake`: stop a stack after a time without requests through
// the ingress proxy and start it on the next one. Reading needs stacks.view, the rest stacks.sleep.manage.
func addStackSleepCommands(st *cobra.Command, g *globals) {
	sl := &cobra.Command{
		Use:   "sleep",
		Short: "Stop a stack after a time without requests and start it again on the next one",
		Long: "Scale-to-zero for a stack served through the ingress plugin. The leader reads the proxy's request\n" +
			"counters every 30 seconds; after --idle without a request the stack's routes are parked behind\n" +
			"McHarbor's wake handler and its containers are stopped. The next request starts it: a browser sees\n" +
			"a starting page that reloads itself, anything else waits up to --hold and then gets 503 with\n" +
			"Retry-After. McHarbor's own stack is refused, and so is a stack no ingress route points at.",
	}
	sl.AddCommand(&cobra.Command{
		Use: "get <stack>", Short: "Show a stack's sleep policy and whether it is awake, asleep or waking", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "stacksleepGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackSleepPath(args[0]), a.stackQuery(), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			return p.Object(v, []Column{
				{Header: "Stack", Path: "stackName"}, {Header: "Enabled", Path: "enabled"}, {Header: "State", Path: "state"},
				{Header: "Sleep after (min)", Path: "idleMinutes"}, {Header: "Hold (s)", Path: "holdSeconds"},
				{Header: "Wake address", Path: "wakeUrl"}, {Header: "Last request", Path: "lastRequestAt"},
				{Header: "Slept", Path: "sleptAt"}, {Header: "Woke", Path: "wokeAt"}, {Header: "Hostnames", Path: "hosts"},
				{Header: "Last problem", Path: "lastError"},
			})
		},
	})

	var idle time.Duration
	var hold time.Duration
	var wake string
	var on, off bool
	set := &cobra.Command{
		Use: "set <stack>", Short: "Set a stack's sleep policy; only the flags you pass change", Args: cobra.ExactArgs(1),
		Example: "  mcharbor stack sleep set shop --on --idle 15m --wake-url http://mcharbor:8705\n" +
			"  mcharbor stack sleep set shop --hold 30s\n" +
			"  mcharbor stack sleep set shop --off",
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if on && off {
				return usageError("--on and --off cannot be combined")
			}
			if f.Changed("idle") && (idle < time.Minute || idle > 7*24*time.Hour || idle%time.Minute != 0) {
				return usageError("--idle must be whole minutes between 1m and 168h, not %s", idle)
			}
			if f.Changed("hold") && (hold < 5*time.Second || hold > 5*time.Minute || hold%time.Second != 0) {
				return usageError("--hold must be whole seconds between 5s and 5m, not %s", hold)
			}
			if f.Changed("wake-url") && wake != "" && !strings.HasPrefix(wake, "http://") && !strings.HasPrefix(wake, "https://") {
				return usageError("--wake-url must be an http or https address such as http://mcharbor:8705")
			}
			if !on && !off && !f.Changed("idle") && !f.Changed("hold") && !f.Changed("wake-url") {
				return usageError("nothing to change: pass at least one of --on, --off, --idle, --hold, --wake-url")
			}
			current, err := g.fetch(cmd, "stacksleepGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackSleepPath(args[0]), a.stackQuery(), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			body := map[string]any{}
			for _, k := range []string{"enabled", "idleMinutes", "holdSeconds", "wakeUrl"} {
				body[k] = lookup(current, k)
			}
			if on {
				body["enabled"] = true
			}
			if off {
				body["enabled"] = false
			}
			if f.Changed("idle") {
				body["idleMinutes"] = int(idle / time.Minute)
			}
			if f.Changed("hold") {
				body["holdSeconds"] = int(hold / time.Second)
			}
			if f.Changed("wake-url") {
				body["wakeUrl"] = wake
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("encoding the policy: %w", err)
			}
			return g.runAction(cmd, "stacksleepSet", Reversible, "update", args[0]+" sleep policy", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, stackSleepPath(args[0]), a.stackQuery(), raw)
			})
		},
	}
	set.Flags().BoolVar(&on, "on", false, "let the stack sleep when idle; it needs an ingress route and a wake address")
	set.Flags().BoolVar(&off, "off", false, "keep the stack awake; a sleeping stack is woken first")
	set.Flags().DurationVar(&idle, "idle", 15*time.Minute, "sleep after this long without a request (1m to 168h)")
	set.Flags().DurationVar(&hold, "hold", time.Minute, "how long a request that is not a page load waits for the stack (5s to 5m)")
	set.Flags().StringVar(&wake, "wake-url", "", "the http(s) address at which the environment's proxy reaches McHarbor, with no path")
	sl.AddCommand(set)

	sl.AddCommand(&cobra.Command{
		Use: "wake <stack>", Short: "Start a sleeping stack now and wait until it is up", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "stacksleepWake", Reversible, "wake", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, stackSleepPath(args[0])+"/wake", a.stackQuery(), []byte("{}"))
			})
		},
	})
	st.AddCommand(sl)
}
