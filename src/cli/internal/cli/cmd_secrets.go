// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

// linkStoreLabels names the store behind a `link:<table>` reference, so the operator reads
// "git repo" instead of a table name.
var linkStoreLabels = map[string]string{
	"registries":              "registry",
	"git_repos":               "git repo",
	"storage_locations":       "storage location",
	"ai_provider_connections": "AI provider",
	"identity_providers":      "identity provider",
	"communication_channels":  "channel",
	"environments":            "environment",
}

// referenceStore turns a reference's resource type into the STORE column: a link reference
// shows its store's readable name, every other type (stack, container, ...) is shown as is.
func referenceStore(v any) string {
	s, _ := v.(string)
	table, isLink := strings.CutPrefix(s, "link:")
	if !isLink {
		return s
	}
	if label, ok := linkStoreLabels[table]; ok {
		return label
	}
	return table
}

// addSecretsCommands registers `secrets used-by`, which lists everything that points at one
// vault secret: credential fields linked to it and the resources that resolve it.
func addSecretsCommands(root *cobra.Command, g *globals) {
	sx := findCommand(root, "secrets")
	if sx == nil {
		sx = &cobra.Command{Use: "secrets", Aliases: []string{"secret"}, Short: "Vault secrets"}
		root.AddCommand(sx)
	}
	var scope, id, resource string
	usedBy := &cobra.Command{
		Use: "used-by <name>", Short: "List where a vault secret is used", Args: cobra.MaximumNArgs(1),
		Long: "used-by lists the credential fields and plugin settings linked to the secret (store, row name,\n" +
			"field) and the resources that resolve it by ${secret:NAME}. The name is looked up in the --env\n" +
			"environment (global secrets are always included). When the same name exists in several scopes\n" +
			"the candidates are listed: narrow with --scope, or pass --id.\n\n" +
			"--resource TYPE:ID turns the question round: it lists the secrets one stack, container, workflow,\n" +
			"module or credential link uses, with the version each runs and whether it is stale.",
		Example: "  mcharbor secrets used-by DB_PASSWORD --scope global\n  mcharbor secrets used-by --id d4kq2\n" +
			"  mcharbor secrets used-by --resource stack:web --env prod",
		RunE: func(cmd *cobra.Command, args []string) error {
			if resource != "" {
				if id != "" || len(args) > 0 || scope != "" {
					return usageError("--resource cannot be combined with a secret name, --id or --scope")
				}
				return runSecretsUsage(cmd, g, resource)
			}
			if id == "" && len(args) == 0 {
				return usageError("a secret name or --id is required")
			}
			if id != "" && len(args) > 0 {
				return usageError("pass either a secret name or --id, not both")
			}
			secretID := id
			if secretID == "" {
				resolved, err := resolveSecretName(g, cmd, args[0], scope)
				if err != nil {
					return err
				}
				secretID = resolved
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "secretsReferences", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsReferences(ctx, secretID)
			})
			if err != nil {
				return err
			}
			rows := listItems(v)
			column := Column{Header: "ENVIRONMENT", Path: "environmentId"}
			if p.format == "table" || p.format == "tsv" {
				names, err := environmentNames(g, cmd, rows)
				if err != nil {
					return err
				}
				for _, row := range rows {
					row["store"] = referenceStore(row["resourceType"])
					if id := lookupString(row, "environmentId"); id != "" {
						row["environment"] = nameOrID(names, id)
					}
				}
				column.Path = "environment"
			}
			return p.List(rows, []Column{
				{Header: "STORE", Path: "store"}, {Header: "NAME", Path: "resourceName"},
				{Header: "FIELD", Path: "field"}, column,
			})
		},
	}
	usedBy.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	usedBy.Flags().StringVar(&id, "id", "", "the secret id, instead of a name")
	usedBy.Flags().StringVar(&resource, "resource", "", "list the secrets one resource uses: stack:<name>, container:<id>, workflow:<id>, module:<id> or link:<table>:<id>")
	sx.AddCommand(usedBy)
	addSecretsSettingsCommands(sx, g)
	addSecretsLifecycleCommands(sx, g)
}

// environmentNames maps environment ids to names for the rows that carry one, so the
// ENVIRONMENT column reads as a name. It asks nothing when no row names an environment.
func environmentNames(g *globals, cmd *cobra.Command, rows []map[string]any) (map[string]string, error) {
	needed := false
	for _, row := range rows {
		if lookupString(row, "environmentId") != "" {
			needed = true
			break
		}
	}
	if !needed {
		return nil, nil
	}
	v, err := g.fetch(cmd, "environmentsList", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.c.EnvironmentsList(ctx)
	})
	if err != nil {
		// Names are a courtesy: the references were read, so show the ids rather than fail.
		cmd.PrintErrf("note: environment names could not be read (%v); showing ids\n", err)
		return nil, nil
	}
	names := map[string]string{}
	for _, env := range listItems(v) {
		names[lookupString(env, "id")] = lookupString(env, "name")
	}
	return names, nil
}

// nameOrID shows an environment's name, or its id when the list does not know it.
func nameOrID(names map[string]string, id string) string {
	if name := names[id]; name != "" {
		return name
	}
	return id
}

// resolveSecretName finds the one secret called name through the list route. More than one
// match is a usage error that lists the candidates, so the operator never acts on a guess.
func resolveSecretName(g *globals, cmd *cobra.Command, name, scope string) (string, error) {
	perPage := "1000"
	search := strings.ToUpper(strings.TrimSpace(name))
	v, err := g.fetch(cmd, "secretsList", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.c.SecretsList(ctx, &client.SecretsListParams{Env: a.env(), PerPage: &perPage, Search: &search})
	})
	if err != nil {
		return "", err
	}
	var matches []map[string]any
	for _, row := range listItems(v) {
		if !strings.EqualFold(lookupString(row, "name"), search) {
			continue
		}
		if scope != "" && !strings.EqualFold(lookupString(row, "scope"), scope) {
			continue
		}
		matches = append(matches, row)
	}
	switch len(matches) {
	case 0:
		return "", usageError("no secret named %q was found; check the name, --scope and --env", name)
	case 1:
		return lookupString(matches[0], "id"), nil
	}
	var b strings.Builder
	for _, m := range matches {
		b.WriteString("\n  " + lookupString(m, "id") + "  scope=" + lookupString(m, "scope"))
		if e := lookupString(m, "environmentName"); e != "" {
			b.WriteString("  environment=" + e)
		}
		if s := lookupString(m, "stackName"); s != "" {
			b.WriteString("  stack=" + s)
		}
	}
	return "", usageError("%d secrets are named %q; pass --scope, --env or --id:%s", len(matches), name, b.String())
}
