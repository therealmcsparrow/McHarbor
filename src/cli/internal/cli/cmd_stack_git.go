// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"
)

// stackGitCommand is `mcharbor stack git`: switch a stack's Redeploy on push on or off and set
// the extra paths whose change redeploys it. The link itself is made with `stack writeback set`;
// this reads it, changes only the push settings and sends it back, so nothing else moves.
func stackGitCommand(g *globals) *cobra.Command {
	var redeploy string
	var watch []string
	var clearWatch bool
	git := &cobra.Command{
		Use: "git <stack>", Short: "Redeploy a stack when a push changes its files", Args: cobra.ExactArgs(1),
		Long: "A push redeploys only the stacks that opted in with --redeploy-on-push=true and whose\n" +
			"branch, compose file, env file or compose folder the push changed. --watch adds a glob\n" +
			"(repeatable); --clear-watch removes them. Needs gitops.manage and stacks.manage on the stack.\n" +
			"The stack must already be linked to a repository (stack writeback set).",
		Example: "  mcharbor stack git web --redeploy-on-push=true --watch 'shared/**'\n  mcharbor stack git web --redeploy-on-push=false",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("redeploy-on-push") && len(watch) == 0 && !clearWatch {
				return usageError("give --redeploy-on-push, --watch or --clear-watch")
			}
			if clearWatch && len(watch) > 0 {
				return usageError("--watch and --clear-watch cannot be combined")
			}
			var enable *bool
			if cmd.Flags().Changed("redeploy-on-push") {
				v, err := strconv.ParseBool(redeploy)
				if err != nil {
					return usageError("--redeploy-on-push must be true or false")
				}
				enable = &v
			}
			current, err := g.fetch(cmd, "gitopsGetStackSource", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, writebackPath(args[0], "source"), nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			body := map[string]any{}
			for _, key := range []string{"repoId", "branch", "composePath", "envPath", "writeback"} {
				body[key] = lookup(current, key)
			}
			if enable != nil {
				body["redeployOnPush"] = *enable
			}
			if len(watch) > 0 {
				body["watchPaths"] = watch
			} else if clearWatch {
				body["watchPaths"] = []string{}
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			risk := Reversible
			if enable != nil && *enable {
				risk = Disruptive
			}
			return g.runAction(cmd, "gitopsSetStackSource", risk, "set push redeploy of", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, writebackPath(args[0], "source"), nil, payload)
			})
		},
	}
	git.Flags().StringVar(&redeploy, "redeploy-on-push", "", "true or false: redeploy this stack when a push changes its files")
	git.Flags().StringArrayVar(&watch, "watch", nil, "extra glob whose change redeploys the stack (repeatable)")
	git.Flags().BoolVar(&clearWatch, "clear-watch", false, "remove the extra watched globs")
	return git
}
