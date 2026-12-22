// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
)

// agentRotateTokenCommand replaces a connected agent's token without anyone seeing the new one.
func agentRotateTokenCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "rotate-token <environment-id>", Short: "Give a connected agent a new token over its own connection", Args: cobra.ExactArgs(1),
		Long: "McHarbor sends the agent a new token, and the old one stops working once the agent has\n" +
			"stored it. The token is never shown, and the agent stays connected. It needs an agent\n" +
			"of this release or newer; a container agent also needs a volume on its data directory.\n" +
			"Needs environments.manage.",
		Example: "  mcharbor agent rotate-token env_123",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "agentRotateToken", Reversible, "rotate the agent token of", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/agents/"+url.PathEscape(args[0])+"/rotate-token", nil, nil)
			})
		},
	}
}
