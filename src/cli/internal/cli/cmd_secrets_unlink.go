// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"

	"github.com/spf13/cobra"
)

// addSecretsUnlinkCommand adds `secrets unlink <name> <reference-id>`: one credential link to a
// secret is cleared, as the Policy tab's Unlink does.
func addSecretsUnlinkCommand(sx *cobra.Command, g *globals) {
	var scope, id string
	unlink := &cobra.Command{
		Use: "unlink [name] <reference-id>", Short: "Unlink one credential field from a vault secret", Args: cobra.RangeArgs(1, 2),
		Long: "Clears the credential link one reference records, so the registry, repository, location, provider or channel\n" +
			"field stops reading this secret and stays empty until a credential is set there again. The reference id is the\n" +
			"id column of `secrets used-by <name> -o json`. Only a credential link can be unlinked here; a stack or container\n" +
			"that uses the secret by name is edited in that resource (the server answers 400 err.secret.reference_not_link).\n" +
			"Needs secrets.manage. The name is looked up in the --env environment plus global secrets; narrow it with\n" +
			"--scope, or pass --id and only the reference id.",
		Example: "  mcharbor secrets unlink REGISTRY_GHCR ref1 --scope global\n  mcharbor secrets unlink --id d4kq2 ref1 --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			secretID, referenceID := id, args[len(args)-1]
			target := id
			switch {
			case id != "" && len(args) != 1:
				return usageError("with --id pass only the reference id")
			case id == "" && len(args) != 2:
				return usageError("a secret name and a reference id are required")
			case id == "":
				resolved, err := resolveSecretName(g, cmd, args[0], scope)
				if err != nil {
					return err
				}
				secretID, target = resolved, args[0]
			}
			return g.runAction(cmd, "secretsUnlinkReference", Disruptive, "unlink a credential from", target, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsUnlinkReference(ctx, secretID, referenceID)
			})
		},
	}
	unlink.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	unlink.Flags().StringVar(&id, "id", "", "the secret id, instead of a name")
	sx.AddCommand(unlink)
}
