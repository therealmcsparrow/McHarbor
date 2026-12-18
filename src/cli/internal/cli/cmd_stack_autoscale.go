// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/spf13/cobra"
)

// stackAutoscalePath is a stack's autoscaling route; the generated client predates it.
func stackAutoscalePath(name string) string {
	return "/api/autoscaler/stacks/" + url.PathEscape(name)
}

// autoscaleServices returns the services array of a stack's autoscaling view.
func autoscaleServices(v any) []any {
	items, _ := lookup(v, "services").([]any)
	return items
}

// addStackAutoscaleCommands adds `stack autoscale get|set`: replica bounds and CPU, memory and
// request-rate targets for one service of a stack. Reading needs stacks.view, setting needs
// stacks.autoscale.manage on the stack.
func addStackAutoscaleCommands(st *cobra.Command, g *globals) {
	as := &cobra.Command{
		Use:   "autoscale",
		Short: "Keep a service's replica count between a minimum and a maximum by load",
		Long: "Autoscaling is off for every service until a policy is set. The leader checks each enabled policy every\n" +
			"30 seconds: any target over its limit scales the service up, and it scales down only when every\n" +
			"configured target is below its limit, after the cooldown, never outside --min and --max.\n" +
			"A service with container_name or a fixed host port cannot run as replicas and is refused.\n" +
			"CPU is Docker's figure per replica (100 is one core), memory is a percentage of the container\n" +
			"limit, and the request rate needs the ingress plugin.",
	}
	as.AddCommand(&cobra.Command{
		Use: "get <stack>", Short: "Show each service of a stack with its autoscaling policy", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "autoscalerGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackAutoscalePath(args[0]), a.stackQuery(), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			return p.List(listItems(v), []Column{
				{Header: "Service", Path: "name"}, {Header: "Enabled", Path: "policy.enabled"},
				{Header: "Min", Path: "policy.minReplicas"}, {Header: "Max", Path: "policy.maxReplicas"},
				{Header: "CPU %", Path: "policy.cpuTarget"}, {Header: "Memory %", Path: "policy.memoryTarget"},
				{Header: "Req/s per replica", Path: "policy.rpsTarget"},
				{Header: "Up cooldown (s)", Path: "policy.scaleUpCooldownSeconds"}, {Header: "Down cooldown (s)", Path: "policy.scaleDownCooldownSeconds"},
				{Header: "Cannot scale", Path: "refusal"}, {Header: "Last decision", Path: "lastDecision"},
			})
		},
	})

	var minR, maxR int
	var cpu, mem, rps float64
	var up, down time.Duration
	var on, off bool
	set := &cobra.Command{
		Use: "set <stack> <service>", Short: "Set a service's autoscaling policy; only the flags you pass change", Args: cobra.ExactArgs(2),
		Example: "  mcharbor stack autoscale set shop web --min 2 --max 10 --cpu 70 --on\n" +
			"  mcharbor stack autoscale set shop web --rps 200 --down-cooldown 10m\n" +
			"  mcharbor stack autoscale set shop web --off",
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if on && off {
				return usageError("--on and --off cannot be combined")
			}
			if f.Changed("min") && minR < 1 {
				return usageError("--min must be at least 1, not %d", minR)
			}
			if f.Changed("max") && maxR < 1 {
				return usageError("--max must be at least 1, not %d", maxR)
			}
			if f.Changed("min") && f.Changed("max") && minR > maxR {
				return usageError("--min %d is above --max %d", minR, maxR)
			}
			for name, v := range map[string]float64{"cpu": cpu, "memory": mem, "rps": rps} {
				if f.Changed(name) && v < 0 {
					return usageError("--%s must not be negative", name)
				}
			}
			if f.Changed("memory") && mem > 100 {
				return usageError("--memory is a percentage and must be at most 100, not %g", mem)
			}
			for name, d := range map[string]time.Duration{"up-cooldown": up, "down-cooldown": down} {
				if f.Changed(name) && (d < 10*time.Second || d > 24*time.Hour) {
					return usageError("--%s must be between 10s and 24h, not %s", name, d)
				}
			}
			if !on && !off && !f.Changed("min") && !f.Changed("max") && !f.Changed("cpu") && !f.Changed("memory") && !f.Changed("rps") &&
				!f.Changed("up-cooldown") && !f.Changed("down-cooldown") {
				return usageError("nothing to change: pass at least one of --on, --off, --min, --max, --cpu, --memory, --rps, --up-cooldown, --down-cooldown")
			}
			view, err := g.fetch(cmd, "autoscalerGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackAutoscalePath(args[0]), a.stackQuery(), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			var current any
			for _, s := range autoscaleServices(view) {
				if lookupString(s, "name") == args[1] {
					current = lookup(s, "policy")
				}
			}
			if current == nil {
				return usageError("stack %s has no service %q; run `stack autoscale get %s` to list them", args[0], args[1], args[0])
			}
			body := map[string]any{}
			for _, k := range []string{"enabled", "minReplicas", "maxReplicas", "cpuTarget", "memoryTarget", "rpsTarget", "scaleUpCooldownSeconds", "scaleDownCooldownSeconds"} {
				body[k] = lookup(current, k)
			}
			if on {
				body["enabled"] = true
			}
			if off {
				body["enabled"] = false
			}
			if f.Changed("min") {
				body["minReplicas"] = minR
			}
			if f.Changed("max") {
				body["maxReplicas"] = maxR
			}
			if f.Changed("cpu") {
				body["cpuTarget"] = cpu
			}
			if f.Changed("memory") {
				body["memoryTarget"] = mem
			}
			if f.Changed("rps") {
				body["rpsTarget"] = rps
			}
			if f.Changed("up-cooldown") {
				body["scaleUpCooldownSeconds"] = int(up / time.Second)
			}
			if f.Changed("down-cooldown") {
				body["scaleDownCooldownSeconds"] = int(down / time.Second)
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("encoding the policy: %w", err)
			}
			path := "/api/autoscaler/stacks/" + url.PathEscape(args[0]) + "/services/" + url.PathEscape(args[1])
			return g.runAction(cmd, "autoscalerSet", Reversible, "update", args[0]+"/"+args[1]+" autoscaling", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, path, a.stackQuery(), raw)
			})
		},
	}
	set.Flags().BoolVar(&on, "on", false, "turn autoscaling on; the policy needs at least one of --cpu, --memory or --rps")
	set.Flags().BoolVar(&off, "off", false, "turn autoscaling off; the replica count stays where it is")
	set.Flags().IntVar(&minR, "min", 1, "fewest replicas to keep running (at least 1)")
	set.Flags().IntVar(&maxR, "max", 1, "most replicas to run (at most 50)")
	set.Flags().Float64Var(&cpu, "cpu", 0, "CPU target per replica, Docker's percent where 100 is one core (0 leaves CPU out)")
	set.Flags().Float64Var(&mem, "memory", 0, "memory target per replica as a percentage of its limit (0 leaves memory out)")
	set.Flags().Float64Var(&rps, "rps", 0, "requests per second per replica, read from the ingress proxy (0 leaves it out)")
	set.Flags().DurationVar(&up, "up-cooldown", time.Minute, "wait after any scale before scaling up again (10s to 24h)")
	set.Flags().DurationVar(&down, "down-cooldown", 5*time.Minute, "wait after any scale before scaling down (10s to 24h)")
	as.AddCommand(set)
	st.AddCommand(as)
}
