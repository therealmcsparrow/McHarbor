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
	var scope, id string
	usedBy := &cobra.Command{
		Use: "used-by <name>", Short: "List where a vault secret is used", Args: cobra.MaximumNArgs(1),
		Long: "used-by lists the credential fields and plugin settings linked to the secret (store, row name,\n" +
			"field) and the resources that resolve it by ${secret:NAME}. The name is looked up in the --env\n" +
			"environment (global secrets are always included). When the same name exists in several scopes\n" +
			"the candidates are listed: narrow with --scope, or pass --id.",
		Example: "  mcharbor secrets used-by DB_PASSWORD --scope global\n  mcharbor secrets used-by --id d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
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
			if p.format == "table" || p.format == "tsv" {
				for _, row := range rows {
					row["store"] = referenceStore(row["resourceType"])
				}
			}
			return p.List(rows, []Column{
				{Header: "STORE", Path: "store"}, {Header: "NAME", Path: "resourceName"},
				{Header: "FIELD", Path: "field"}, {Header: "ENVIRONMENT", Path: "environmentId"},
			})
		},
	}
	usedBy.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	usedBy.Flags().StringVar(&id, "id", "", "the secret id, instead of a name")
	sx.AddCommand(usedBy)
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
