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

	"github.com/spf13/cobra"
)

// Vault UX routes the generated client predates.
const (
	secretsSettingsPath = "/api/secrets/settings"
	secretsUsagePath    = "/api/secrets/usage"
)

func stackEnvVaultPath(name string) string {
	return "/api/stacks/" + url.PathEscape(name) + "/env-vars/vault"
}

// addStackEnvVaultCommand adds `stack env vault`: move stored variables into the vault. The server
// reads the values itself, so nothing secret passes through the CLI. Needs stacks.manage on the
// stack and secrets.manage plus secrets.use at the target scope.
func addStackEnvVaultCommand(envCmd *cobra.Command, g *globals) {
	var scope string
	var link, acceptDifferent bool
	cmd := &cobra.Command{
		Use:   "vault <stack> KEY[=NAME]...",
		Short: "Move stored stack variables into the vault and replace them with references",
		Long: "vault moves each KEY's stored value into a new vault secret (named NAME, or <STACK>_<KEY> by\n" +
			"default) and replaces the variable with ${secret:NAME}. The value is read on the server and never\n" +
			"reaches this terminal. With --link, an existing secret of that name is linked instead; when it\n" +
			"holds a different value the link is refused unless --accept-different. NAME is sent as typed\n" +
			"(vault names are uppercase). All or nothing: when the stack cannot be saved, every secret this\n" +
			"call created is removed again.",
		Example: "  mcharbor stack env vault web DB_PASSWORD API_TOKEN=WEB_API\n" +
			"  mcharbor stack env vault web DB_PASSWORD --scope environment",
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if scope != "stack" && scope != "environment" {
				return usageError("--scope must be stack or environment, not %q", scope)
			}
			if acceptDifferent && !link {
				return usageError("--accept-different only applies with --link")
			}
			rows := make([]map[string]any, 0, len(args)-1)
			seen := map[string]bool{}
			for _, arg := range args[1:] {
				key, name, _ := strings.Cut(arg, "=")
				key = strings.TrimSpace(key)
				if !stackEnvKey.MatchString(key) {
					return usageError("%q is not a valid variable name", key)
				}
				if seen[key] {
					return usageError("%s is listed twice", key)
				}
				seen[key] = true
				// The name goes as typed: the server matches and validates it exactly as it stores it,
				// so a link never lands on a different secret than the one named.
				row := map[string]any{"key": key, "name": strings.TrimSpace(name), "link": link}
				if acceptDifferent {
					row["acceptDifferent"] = true
				}
				rows = append(rows, row)
			}
			raw, err := json.Marshal(map[string]any{"rows": rows, "scope": scope})
			if err != nil {
				return fmt.Errorf("encoding the move: %w", err)
			}
			return g.runAction(cmd, "stacksVaultEnvRows", Reversible, "move to the vault", args[0]+" "+strings.Join(args[1:], " "),
				func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPost, stackEnvVaultPath(args[0]), a.stackQuery(), raw)
				})
		},
	}
	cmd.Flags().StringVar(&scope, "scope", "stack", "where the new secrets live: stack or environment")
	cmd.Flags().BoolVar(&link, "link", false, "link an existing secret of that name instead of creating one")
	cmd.Flags().BoolVar(&acceptDifferent, "accept-different", false,
		"with --link, link even when the secret holds a different value; the stack then runs the secret's value")
	envCmd.AddCommand(cmd)
}

// addSecretsSettingsCommands adds `secrets settings get|set`. Reading needs secrets.view; setting
// needs secrets.manage_global. Turning solo reveal on also needs a step-up in the web interface,
// so from the CLI only `--solo-reveal off` succeeds.
func addSecretsSettingsCommands(sx *cobra.Command, g *globals) {
	settings := &cobra.Command{Use: "settings", Short: "Installation-wide vault settings"}
	settings.AddCommand(&cobra.Command{
		Use: "get", Short: "Show the vault settings", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "secretsGetSettings", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretsSettingsPath, nil, map[string]string{"Accept": jsonContent})
			}, []Column{{Header: "Solo reveal", Path: "soloReveal"}})
		},
	})
	var solo string
	set := &cobra.Command{
		Use: "set", Short: "Change the vault settings", Args: cobra.NoArgs,
		Long: "--solo-reveal on lets a secrets.manage_global holder reveal a value without a second person\n" +
			"approving an elevation; the step-up, reason, rate limit, audit and notice still apply. Turning it\n" +
			"on needs a step-up in the web interface, so the CLI can only turn it off.",
		Example: "  mcharbor secrets settings set --solo-reveal off",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if solo != "on" && solo != "off" {
				return usageError("--solo-reveal must be on or off, not %q", solo)
			}
			raw, err := json.Marshal(map[string]bool{"soloReveal": solo == "on"})
			if err != nil {
				return fmt.Errorf("encoding the settings: %w", err)
			}
			return g.runAction(cmd, "secretsPutSettings", Disruptive, "set solo reveal "+solo, "vault settings",
				func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPut, secretsSettingsPath, nil, raw)
				})
		},
	}
	set.Flags().StringVar(&solo, "solo-reveal", "", "on or off")
	settings.AddCommand(set)
	sx.AddCommand(settings)
}

// parseUsageResource reads the TYPE:ID of `secrets used-by --resource`; a link type keeps its table.
func parseUsageResource(v string) (string, string, error) {
	resourceType, id, ok := strings.Cut(v, ":")
	if resourceType == "link" {
		table, rest, more := strings.Cut(id, ":")
		resourceType, id, ok = "link:"+table, rest, more
	}
	if !ok || id == "" {
		return "", "", usageError("--resource must be TYPE:ID, such as stack:web, container:db or link:registries:<id>")
	}
	switch {
	case resourceType == "stack", resourceType == "container", resourceType == "workflow", resourceType == "module",
		strings.HasPrefix(resourceType, "link:") && len(resourceType) > len("link:"):
		return resourceType, id, nil
	}
	return "", "", usageError("--resource type %q is not stack, container, workflow, module or link:<table>", resourceType)
}

// runSecretsUsage lists the secrets one resource uses: names, fields and staleness, never values.
func runSecretsUsage(cmd *cobra.Command, g *globals, resource string) error {
	resourceType, id, err := parseUsageResource(resource)
	if err != nil {
		return err
	}
	return g.runList(cmd, "secretsUsage", func(ctx context.Context, a *API) (*http.Response, error) {
		q := a.stackQuery()
		q.Set("resourceType", resourceType)
		q.Set("resourceId", id)
		return a.rawGet(ctx, secretsUsagePath, q, map[string]string{"Accept": jsonContent})
	}, []Column{
		{Header: "SECRET", Path: "name"}, {Header: "SCOPE", Path: "scope"}, {Header: "FIELD", Path: "field"},
		{Header: "APPLIED", Path: "appliedVersion"}, {Header: "CURRENT", Path: "currentVersion"}, {Header: "STALE", Path: "stale"},
	})
}
