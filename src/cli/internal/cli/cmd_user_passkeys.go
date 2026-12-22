// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
)

// userPasskeysCommand lists and removes another user's passkeys. Adding one needs the device itself, so
// that exists only in the browser.
func userPasskeysCommand(g *globals) *cobra.Command {
	root := &cobra.Command{Use: "passkeys", Short: "A user's passkeys: list them, or remove one when a device is lost"}
	root.AddCommand(&cobra.Command{
		Use: "list <user-id>", Aliases: []string{"ls"}, Short: "List a user's passkeys", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runList(cmd, "passkeysListFor", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodGet, "/api/users/"+url.PathEscape(args[0])+"/passkeys", nil, nil)
			}, []Column{
				{Header: "ID", Path: "id"}, {Header: "NAME", Path: "name"}, {Header: "USABLE", Path: "usable"},
				{Header: "LAST USED", Path: "lastUsedAt"}, {Header: "ADDED", Path: "createdAt"},
			})
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "remove <user-id> <passkey-id>", Aliases: []string{"rm"}, Short: "Remove a user's passkey (irreversible); open sessions stay open", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "passkeysDeleteFor", Irreversible, "remove", args[1], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/users/"+url.PathEscape(args[0])+"/passkeys/"+url.PathEscape(args[1]), nil, nil)
			})
		},
	})
	return root
}
