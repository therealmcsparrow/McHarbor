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

// stackHooksPath is a stack's deploy hooks route; the generated client predates it.
func stackHooksPath(name string) string { return "/api/stacks/" + url.PathEscape(name) + "/hooks" }

func (a *API) stackQuery() url.Values {
	q := url.Values{}
	if a.target.Env != "" {
		q.Set("env", a.target.Env)
	}
	return q
}

// addStackHooksCommands adds `stack hooks get|set`: the workflows a stack runs before and after
// each deploy. Reading needs stacks.view, setting stacks.hooks.manage on the stack and workflows.view.
func addStackHooksCommands(st *cobra.Command, g *globals) {
	hooks := &cobra.Command{
		Use:   "hooks",
		Short: "Workflows a stack runs before and after it deploys",
		Long: "A before-deploy hook is a workflow the deploy waits for; when it fails or times out the deploy is\n" +
			"refused (--on-failure refuse, the default) or goes ahead with a warning (warn). An after-deploy hook\n" +
			"starts in the background on success, on failure or always. The hook workflow starts at its Stack Deploy\n" +
			"trigger node and receives the stack, environment, action, actor and compose hash.",
	}
	hooks.AddCommand(&cobra.Command{
		Use: "get <stack>", Short: "Show a stack's deploy hooks", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runGet(cmd, "stacksGetDeployHooks", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackHooksPath(args[0]), a.stackQuery(), map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "Before workflow", Path: "beforeWorkflowName"}, {Header: "Before workflow id", Path: "beforeWorkflowId"},
				{Header: "Timeout (s)", Path: "beforeTimeoutSeconds"}, {Header: "On failure", Path: "beforeOnFailure"},
				{Header: "After workflow", Path: "afterWorkflowName"}, {Header: "After workflow id", Path: "afterWorkflowId"},
				{Header: "After when", Path: "afterWhen"}, {Header: "Available", Path: "available"},
			})
		},
	})

	var before, after, onFailure, afterWhen string
	var timeout time.Duration
	var clearBefore, clearAfter bool
	set := &cobra.Command{
		Use: "set <stack>", Short: "Set a stack's deploy hooks; only the flags you pass change", Args: cobra.ExactArgs(1),
		Example: "  mcharbor stack hooks set web --before wf123 --before-timeout 10m --on-failure refuse\n" +
			"  mcharbor stack hooks set web --after wf456 --after-when failure\n" +
			"  mcharbor stack hooks set web --clear-before",
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			if f.Changed("on-failure") && onFailure != "refuse" && onFailure != "warn" {
				return usageError("--on-failure must be refuse or warn, not %q", onFailure)
			}
			if f.Changed("after-when") && afterWhen != "success" && afterWhen != "failure" && afterWhen != "always" {
				return usageError("--after-when must be success, failure or always, not %q", afterWhen)
			}
			if f.Changed("before-timeout") && (timeout < time.Second || timeout > time.Hour) {
				return usageError("--before-timeout must be between 1s and 1h, not %s", timeout)
			}
			if (clearBefore && f.Changed("before")) || (clearAfter && f.Changed("after")) {
				return usageError("--clear-before and --clear-after cannot be combined with --before or --after")
			}
			if !f.Changed("before") && !f.Changed("after") && !f.Changed("on-failure") && !f.Changed("after-when") && !f.Changed("before-timeout") && !clearBefore && !clearAfter {
				return usageError("nothing to change: pass at least one of --before, --after, --before-timeout, --on-failure, --after-when, --clear-before, --clear-after")
			}
			current, err := g.fetch(cmd, "stacksGetDeployHooks", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackHooksPath(args[0]), a.stackQuery(), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			body := map[string]any{}
			for _, k := range []string{"beforeWorkflowId", "beforeTimeoutSeconds", "beforeOnFailure", "afterWorkflowId", "afterWhen"} {
				body[k] = lookup(current, k)
			}
			if f.Changed("before") {
				body["beforeWorkflowId"] = before
			}
			if clearBefore {
				body["beforeWorkflowId"] = ""
			}
			if f.Changed("after") {
				body["afterWorkflowId"] = after
			}
			if clearAfter {
				body["afterWorkflowId"] = ""
			}
			if f.Changed("before-timeout") {
				body["beforeTimeoutSeconds"] = int(timeout / time.Second)
			}
			if f.Changed("on-failure") {
				body["beforeOnFailure"] = onFailure
			}
			if f.Changed("after-when") {
				body["afterWhen"] = afterWhen
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("encoding the hooks: %w", err)
			}
			return g.runAction(cmd, "stacksPutDeployHooks", Reversible, "update", args[0]+" hooks", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, stackHooksPath(args[0]), a.stackQuery(), raw)
			})
		},
	}
	set.Flags().StringVar(&before, "before", "", "id of the workflow to run before each deploy; the deploy waits for it")
	set.Flags().DurationVar(&timeout, "before-timeout", 5*time.Minute, "how long the deploy waits for the before-deploy workflow (1s to 1h)")
	set.Flags().StringVar(&onFailure, "on-failure", "refuse", "when the before-deploy workflow fails or times out: refuse the deploy, or warn and continue")
	set.Flags().StringVar(&after, "after", "", "id of the workflow to start after each deploy; it is not waited for")
	set.Flags().StringVar(&afterWhen, "after-when", "success", "when the after-deploy workflow starts: success, failure or always")
	set.Flags().BoolVar(&clearBefore, "clear-before", false, "remove the before-deploy hook")
	set.Flags().BoolVar(&clearAfter, "clear-after", false, "remove the after-deploy hook")
	hooks.AddCommand(set)
	st.AddCommand(hooks)
}
