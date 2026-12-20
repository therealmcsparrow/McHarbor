// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

var moveReviewColumns = []Column{
	{Header: "FROM", Path: "fromFolder"}, {Header: "TO", Path: "toFolder"}, {Header: "MOVED AT", Path: "movedAt"},
	{Header: "MOVED BY", Path: "movedBy"}, {Header: "LINKS", Path: "referenceCount"},
}

// addSecretsMoveReviewCommands adds `secrets move-review get|done`: a secret moved to another folder
// while in use is flagged until someone has checked the places that use it.
func addSecretsMoveReviewCommands(sx *cobra.Command, g *globals) {
	var scope, id string
	review := &cobra.Command{
		Use: "move-review", Aliases: []string{"review"}, Short: "Read and clear the flag on a secret that was moved while in use",
		Long: "A secret moved to another folder while something uses it is flagged, and `secrets list` marks it REVIEW.\n" +
			"The folder's access does not follow the secret, so check what uses it (`secrets used-by`), then clear the flag.\n" +
			"get needs secrets.view; done needs secrets.manage. The name is looked up in the --env environment plus global\n" +
			"secrets; narrow a name found in several scopes with --scope, or pass --id.",
	}
	resolve := func(cmd *cobra.Command, args []string) (string, error) {
		if id != "" && len(args) > 0 {
			return "", usageError("pass either a secret name or --id, not both")
		}
		if id != "" {
			return id, nil
		}
		if len(args) == 0 {
			return "", usageError("a secret name or --id is required")
		}
		return resolveSecretName(g, cmd, args[0], scope)
	}

	get := &cobra.Command{
		Use: "get [name]", Short: "Show a secret's open move review, if it has one", Args: cobra.MaximumNArgs(1),
		Example: "  mcharbor secrets move-review get DB_PASSWORD --scope global",
		RunE: func(cmd *cobra.Command, args []string) error {
			secretID, err := resolve(cmd, args)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "secretsGetMoveReview", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsGetMoveReview(ctx, secretID)
			})
			if err != nil {
				return err
			}
			if v == nil {
				if p.format == "table" {
					p.Message("no open move review")
					return nil
				}
				return p.Object(map[string]any{"secretId": secretID, "moveReview": nil}, nil)
			}
			return p.Object(v, moveReviewColumns)
		},
	}

	done := &cobra.Command{
		Use: "done [name]", Short: "Clear a secret's move review once its links were checked", Args: cobra.MaximumNArgs(1),
		Long: "Reads the open review first and clears exactly that move, so a secret moved again in between stays flagged\n" +
			"(the server answers 409 err.secret.move_review_stale). Nothing open exits 5.",
		Example: "  mcharbor secrets move-review done DB_PASSWORD --scope global",
		RunE: func(cmd *cobra.Command, args []string) error {
			secretID, err := resolve(cmd, args)
			if err != nil {
				return err
			}
			current, err := g.fetch(cmd, "secretsGetMoveReview", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsGetMoveReview(ctx, secretID)
			})
			if err != nil {
				return err
			}
			if current == nil {
				return &Error{Code: ExitNotFound, Operation: "secretsGetMoveReview", Message: "this secret has no open move review"}
			}
			movedAt := lookupString(current, "movedAt")
			target := secretID
			if len(args) > 0 {
				target = args[0]
			}
			return g.runAction(cmd, "secretsMarkMoveReviewed", Reversible, "clear the move review of", target, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsMarkMoveReviewed(ctx, secretID, &client.SecretsMarkMoveReviewedParams{MovedAt: &movedAt})
			})
		},
	}

	review.PersistentFlags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	review.PersistentFlags().StringVar(&id, "id", "", "the secret id, instead of a name")
	review.AddCommand(get, done)
	sx.AddCommand(review)
}
