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

// stackGitCommand is `mcharbor stack git`: switch a stack's Redeploy on push on or off, set
// the extra paths whose change redeploys it, and set the vault secrets a deploy from the
// repository may reference. The link itself is made with `stack writeback set`; the push
// settings are read, changed and sent back, so nothing else moves.
func stackGitCommand(g *globals) *cobra.Command {
	var redeploy string
	var watch, allow []string
	var clearWatch, clearAllow bool
	git := &cobra.Command{
		Use: "git <stack>", Short: "Redeploy a stack on push and set the vault secrets its repository may use", Args: cobra.ExactArgs(1),
		Long: "A push redeploys only the stacks that opted in with --redeploy-on-push=true and whose\n" +
			"branch, compose file, env file or compose folder the push changed. --watch adds a glob\n" +
			"(repeatable); --clear-watch removes them. Needs gitops.manage and stacks.manage on the stack.\n" +
			"--allow-secret NAME (repeatable) sets the whole list of vault secrets the repository's compose\n" +
			"and env files may reference; a deploy from the repository that references any other is refused.\n" +
			"--clear-allowed-secrets empties it. Each newly allowed secret also needs secrets.use at its scope.\n" +
			"The stack must already be linked to a repository (stack writeback set).",
		Example: "  mcharbor stack git web --redeploy-on-push=true --watch 'shared/**'\n" +
			"  mcharbor stack git web --redeploy-on-push=false\n" +
			"  mcharbor stack git web --allow-secret DB_PASSWORD --allow-secret API_KEY",
		RunE: func(cmd *cobra.Command, args []string) error {
			pushChange := cmd.Flags().Changed("redeploy-on-push") || len(watch) > 0 || clearWatch
			allowChange := len(allow) > 0 || clearAllow
			if !pushChange && !allowChange {
				return usageError("give --redeploy-on-push, --watch, --clear-watch, --allow-secret or --clear-allowed-secrets")
			}
			if clearWatch && len(watch) > 0 {
				return usageError("--watch and --clear-watch cannot be combined")
			}
			if clearAllow && len(allow) > 0 {
				return usageError("--allow-secret and --clear-allowed-secrets cannot be combined")
			}
			var enable *bool
			if cmd.Flags().Changed("redeploy-on-push") {
				v, err := strconv.ParseBool(redeploy)
				if err != nil {
					return usageError("--redeploy-on-push must be true or false")
				}
				enable = &v
			}
			if pushChange {
				if err := setPushSettings(cmd, g, args[0], enable, watch, clearWatch); err != nil {
					return err
				}
			}
			if !allowChange {
				return nil
			}
			list := allow
			if list == nil {
				list = []string{}
			}
			payload, err := json.Marshal(map[string]any{"secrets": list})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "gitopsSetAllowedSecrets", Disruptive, "set the allowed vault secrets of", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, writebackPath(args[0], "allowed-secrets"), nil, payload)
			})
		},
	}
	git.Flags().StringVar(&redeploy, "redeploy-on-push", "", "true or false: redeploy this stack when a push changes its files")
	git.Flags().StringArrayVar(&watch, "watch", nil, "extra glob whose change redeploys the stack (repeatable)")
	git.Flags().BoolVar(&clearWatch, "clear-watch", false, "remove the extra watched globs")
	git.Flags().StringArrayVar(&allow, "allow-secret", nil, "vault secret the repository's files may reference; sets the whole list (repeatable)")
	git.Flags().BoolVar(&clearAllow, "clear-allowed-secrets", false, "allow no vault secret in the repository's files")
	return git
}

// setPushSettings reads the stack's Git source, changes only the push settings and sends it back.
func setPushSettings(cmd *cobra.Command, g *globals, stack string, enable *bool, watch []string, clearWatch bool) error {
	current, err := g.fetch(cmd, "gitopsGetStackSource", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, writebackPath(stack, "source"), nil, map[string]string{"Accept": jsonContent})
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
	return g.runAction(cmd, "gitopsSetStackSource", risk, "set push redeploy of", stack, func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPut, writebackPath(stack, "source"), nil, payload)
	})
}
