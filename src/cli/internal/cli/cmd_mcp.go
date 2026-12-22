// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

// mcpSessionRequired is the server's own code for the consent routes refusing a key.
const mcpSessionRequired = "err.mcp.session_required"

// addMCPCommands adds `mcharbor mcp`: the client configuration for the MCP endpoint
// and whether it is on. Switching it and deciding held actions stay in the web
// interface, because the server refuses an API key there and the CLI holds only keys.
func addMCPCommands(root *cobra.Command, g *globals) {
	mcp := &cobra.Command{
		Use:   "mcp",
		Short: "The MCP endpoint for outside AI agents: client config and status",
		Long: "McHarbor serves its AI tools over the Model Context Protocol at /api/mcp to API keys\n" +
			"holding ai_assistant.mcp. Reads run at once; a tool that changes something is held\n" +
			"until a person approves it under Settings, AI, MCP server.\n\n" +
			"Approving, denying and listing held actions, and switching the endpoint on or off, are\n" +
			"refused to every API key so an agent cannot approve its own actions. The CLI signs in\n" +
			"with an API key (login --device mints one too), so those steps are done in the browser.",
	}

	var showURLOnly bool
	config := &cobra.Command{
		Use: "config", Short: "Print the command that adds McHarbor to Claude Code", Args: cobra.NoArgs,
		Long: "Prints the endpoint and a `claude mcp add` line for the current context. The API key\n" +
			"is never printed; replace <api-key> with a key that holds ai_assistant.mcp.",
		Example: "  mcharbor mcp config\n  mcharbor mcp config --url-only",
		RunE: func(_ *cobra.Command, _ []string) error {
			a, err := g.api()
			if err != nil {
				return err
			}
			endpoint := strings.TrimRight(a.target.URL, "/") + "/api/mcp"
			if showURLOnly {
				emitln(g.stdout, endpoint)
				return nil
			}
			emitf(g.stdout, "Endpoint: %s\n", endpoint)
			if a.target.SigningSecret != "" {
				// A client with fixed headers cannot sign each request; the local proxy does.
				emitln(g.stdout, "This key requires signed requests. Run `mcharbor mcp proxy`, then:")
				emitf(g.stdout, "claude mcp add --transport http mcharbor http://127.0.0.1:8765%s\n", mcpPath)
				return nil
			}
			emitf(g.stdout, "claude mcp add --transport http mcharbor %s --header \"Authorization: Bearer <api-key>\"\n", endpoint)
			return nil
		},
	}
	config.Flags().BoolVar(&showURLOnly, "url-only", false, "print only the endpoint URL")

	status := &cobra.Command{
		Use: "status", Short: "Whether the MCP endpoint is switched on", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "aiAssistantGetMCPSettings", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/ai-assistant/mcp/settings", url.Values{}, map[string]string{"Accept": jsonContent})
			}, []Column{{Header: "ENABLED", Path: "enabled"}})
		},
	}

	mcp.AddCommand(config, status, mcpProxyCommand(g))
	for _, use := range []string{"on", "off", "actions", "approve", "deny"} {
		mcp.AddCommand(sessionOnlyMCPCommand(use))
	}
	root.AddCommand(mcp)
}

// sessionOnlyMCPCommand keeps a former subcommand answering with the reason it moved
// to the browser, so a runbook that still calls it learns why instead of "unknown command".
// It never contacts the server: the server would refuse the key, and must keep doing so.
func sessionOnlyMCPCommand(use string) *cobra.Command {
	return &cobra.Command{
		Use: use, Hidden: true, DisableFlagParsing: true,
		Short: "Done in the web interface: Settings, AI, MCP server",
		RunE: func(_ *cobra.Command, _ []string) error {
			return &Error{
				Code:       ExitForbidden,
				ServerCode: mcpSessionRequired,
				Message: "mcp " + use + " is done in the web interface, under Settings, AI, MCP server: " +
					"the server refuses every API key here so an agent holding one cannot approve its own " +
					"actions, and the CLI signs in only with API keys",
			}
		},
	}
}
