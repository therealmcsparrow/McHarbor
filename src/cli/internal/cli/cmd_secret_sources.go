// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

const secretSourcesPath = "/api/secrets/sources" //nolint:gosec // G101: an API path, not a credential

// addSecretSourceCommands registers `secrets source list|add|test|remove` and `secrets sync`, the
// CLI half of the external secret managers: a source names a plugin's provider type, a vault
// secret holding its login and how its values reach a deploy.
func addSecretSourceCommands(root *cobra.Command, g *globals) {
	sx := findCommand(root, "secrets")
	if sx == nil {
		sx = &cobra.Command{Use: "secrets", Aliases: []string{"secret"}, Short: "Vault secrets"}
		root.AddCommand(sx)
	}
	src := &cobra.Command{Use: "source", Aliases: []string{"sources"}, Short: "External secret managers the vault reads from"}
	src.AddCommand(secretSourceList(g), secretSourceDangling(g), secretSourceAdd(g), secretSourceTest(g), secretSourceRemove(g))
	sx.AddCommand(src, secretSync(g))
}

func secretSourceList(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List external sources", Args: cobra.NoArgs,
		Example: "  mcharbor secrets source list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "secretsSourceList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretSourcesPath, nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			return p.List(listItems(v), []Column{
				{Header: "NAME", Path: "name"}, {Header: "PROVIDER", Path: "providerType"},
				{Header: "MODE", Path: "mode"}, {Header: "TTL", Path: "cacheTtlSeconds"},
				{Header: "AVAILABLE", Path: "available"}, {Header: "LAST TEST", Path: "lastTestOk"},
				{Header: "ID", Path: "id"},
			})
		},
	}
}

func secretSourceDangling(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "dangling", Short: "List references to a source that was removed or renamed", Args: cobra.NoArgs,
		Long: "dangling lists every stack, container or workflow that saved a reference to an external source\n" +
			"that no longer answers to that name; its next deploy fails. WHY is removed, renamed, or reapprove\n" +
			"(a source of that name exists again but the approval went with the old one). Fix one by changing the\n" +
			"reference or restoring the source and saving the resource again. Reads names and ids, never a value.\n" +
			"Needs secrets.view.",
		Example: "  mcharbor secrets source dangling",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "secretsSourceDangling", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretSourcesPath+"/dangling", nil, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "RESOURCE", Path: "resourceName"}, {Header: "TYPE", Path: "resourceType"}, {Header: "ID", Path: "resourceId"},
				{Header: "REFERENCE", Path: "ref"}, {Header: "WHY", Path: "reason"}, {Header: "REMOVED", Path: "removedAt"},
			})
		},
	}
}

func secretSourceAdd(g *globals) *cobra.Command {
	var provider, credsName, credsID, mode, envID string
	var ttl int
	var settings []string
	cmd := &cobra.Command{
		Use: "add <name>", Short: "Add an external source", Args: cobra.ExactArgs(1),
		Long: "add registers an external secret manager. Its login is a vault secret: name it with\n" +
			"--credentials (looked up among global secrets) or --credentials-id. Settings that are not\n" +
			"secret (address, mount, project) go in --set key=value; the server refuses a token or a\n" +
			"password there. --mode is copy (default: fetched once, kept sealed with the source), cache (kept for --ttl\n" +
			"seconds) or live (fetched on every deploy, never stored). Needs secrets.manage_global.",
		Example: "  mcharbor secrets source add bao --provider vault --credentials BAO_TOKEN \\\n" +
			"    --set address=https://bao.example.com --set mount=kv\n" +
			"  mcharbor secrets source add infisical --provider infisical --credentials INFISICAL_LOGIN --mode cache --ttl 600",
		RunE: func(cmd *cobra.Command, args []string) error {
			if provider == "" {
				return usageError("--provider is required (the provider type an installed secrets plugin serves)")
			}
			if (credsName == "") == (credsID == "") {
				return usageError("pass exactly one of --credentials <SECRET_NAME> or --credentials-id <id>")
			}
			config := map[string]string{}
			for _, kv := range settings {
				k, v, found := strings.Cut(kv, "=")
				if !found || strings.TrimSpace(k) == "" {
					return usageError("--set takes key=value, got %q", kv)
				}
				config[strings.TrimSpace(k)] = v
			}
			if credsID == "" {
				resolved, err := resolveSecretName(g, cmd, credsName, "global")
				if err != nil {
					return err
				}
				credsID = resolved
			}
			payload, err := json.Marshal(map[string]any{
				"name": args[0], "providerType": provider, "config": config,
				"credentialsSecretId": credsID, "mode": mode, "cacheTtlSeconds": ttl, "environmentId": envID,
			})
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "secretsSourceCreate", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretSourcesPath, nil, payload)
			})
			if err != nil {
				return err
			}
			if p.format == "table" {
				p.Message("%s: added", args[0])
				return nil
			}
			return p.Object(v, nil)
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "provider type served by an installed secrets plugin (vault, infisical, ...)")
	cmd.Flags().StringVar(&envID, "environment", "", "scope the source to one environment id; omitted means installation-wide")
	cmd.Flags().StringVar(&credsName, "credentials", "", "name of the global vault secret holding the source's login")
	cmd.Flags().StringVar(&credsID, "credentials-id", "", "id of the vault secret holding the source's login")
	cmd.Flags().StringVar(&mode, "mode", "copy", "copy, cache or live")
	cmd.Flags().IntVar(&ttl, "ttl", 0, "cache lifetime in seconds for --mode cache (10-86400, default 300)")
	cmd.Flags().StringArrayVar(&settings, "set", nil, "a non-secret setting as key=value; repeatable")
	return cmd
}

// sourceID finds one source by id or name through the list route.
func sourceID(g *globals, cmd *cobra.Command, ref string) (string, error) {
	id, _, err := findSource(g, cmd, ref)
	return id, err
}

// findSource finds one source by id or name and also returns its environment ("" when
// installation-wide), which a test sends as ?env= so the route gate checks the source's own scope.
func findSource(g *globals, cmd *cobra.Command, ref string) (string, string, error) {
	v, err := g.fetch(cmd, "secretsSourceList", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, secretSourcesPath, nil, map[string]string{"Accept": jsonContent})
	})
	if err != nil {
		return "", "", err
	}
	for _, row := range listItems(v) {
		if lookupString(row, "id") == ref || lookupString(row, "name") == ref {
			return lookupString(row, "id"), lookupString(row, "environmentId"), nil
		}
	}
	return "", "", usageError("no external source named %q; see mcharbor secrets source list", ref)
}

func secretSourceTest(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "test <name|id>", Short: "Check a source's address and login", Args: cobra.ExactArgs(1),
		Long:    "test asks the source's plugin to sign in with the stored login. It fetches no secret value. Needs secrets.use where the source lives.",
		Example: "  mcharbor secrets source test bao",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, envID, err := findSource(g, cmd, args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			var query url.Values
			if envID != "" {
				query = url.Values{"env": {envID}}
			}
			v, err := g.fetch(cmd, "secretsSourceTest", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretSourcesPath+"/"+url.PathEscape(id)+"/test", query, []byte("{}"))
			})
			if err != nil {
				return err
			}
			res, _ := v.(map[string]any)
			if okVal, _ := res["ok"].(bool); !okVal {
				return &Error{Code: ExitFailure, Message: args[0] + ": test failed (" + lookupString(res, "reason") + ")"}
			}
			if p.format == "table" {
				p.Message("%s: ok", args[0])
				return nil
			}
			return p.Object(v, nil)
		},
	}
}

func secretSourceRemove(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "remove <name|id>", Aliases: []string{"rm"}, Short: "Remove an external source (irreversible)", Args: cobra.ExactArgs(1),
		Long: "References to the source fail from then on. Vault copies it made stay in the vault.\n" +
			"Cannot be undone: pass --confirm <name|id> exactly as given. Needs secrets.manage_global.",
		Example: "  mcharbor secrets source remove bao --confirm bao",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := g.confirm(Irreversible, "remove", args[0]); err != nil {
				return err
			}
			id, err := sourceID(g, cmd, args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			if _, err := g.fetch(cmd, "secretsSourceDelete", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, secretSourcesPath+"/"+url.PathEscape(id), nil, nil)
			}); err != nil {
				return err
			}
			if p.format == "table" {
				p.Message("%s: removed", args[0])
				return nil
			}
			return p.Object(map[string]any{"target": args[0], "action": "remove", "ok": true}, nil)
		},
	}
}

func secretSync(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "sync <ref>", Short: "Refresh the vault copy of an external secret", Args: cobra.ExactArgs(1),
		Long: "sync fetches ext://<source>/<path>[#field] again and rotates its vault copy. Only a source in\n" +
			"copy mode keeps copies. Needs secrets.manage_global.",
		Example: "  mcharbor secrets sync 'ext://bao/app/db#password'",
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(args[0]), "${secret:"), "}")
			if !strings.HasPrefix(ref, "ext://") {
				return usageError("%q is not an external reference; use ext://<source>/<path>[#field]", args[0])
			}
			payload, err := json.Marshal(map[string]string{"ref": ref})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "secretsSourceSync", Reversible, "sync", ref, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretSourcesPath+"/sync", nil, payload)
			})
		},
	}
}
