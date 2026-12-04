// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
)

// addPluginCatalogTrust hangs `trust` under `plugin catalog`, which keeps listing the catalog
// when run on its own.
func addPluginCatalogTrust(pl *cobra.Command, g *globals) {
	catalog := findCommand(pl, "catalog")
	if catalog == nil {
		catalog = &cobra.Command{Use: "catalog", Short: "The plugin store catalog"}
		pl.AddCommand(catalog)
	}
	catalog.AddCommand(&cobra.Command{
		Use:   "trust",
		Short: "Whether each plugin catalog source verified, and why one was refused",
		Long: "trust shows, per catalog source, whether this host verified it against its trust list, " +
			"the root, index and timestamp versions it accepted, when the signature expires, whether it is " +
			"serving its last accepted copy, and the server's own message when it refused a fresh one. Needs plugins.view.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "appstorePluginsCatalogTrust", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/appstore/plugins/catalog/trust", url.Values{}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "SOURCE", Path: "name"}, {Header: "STATE", Path: "state"}, {Header: "REASON", Path: "reason"},
				{Header: "ROOT", Path: "root_version"}, {Header: "INDEX", Path: "index_version"},
				{Header: "TIMESTAMP", Path: "timestamp_version"}, {Header: "EXPIRES", Path: "expires"},
				{Header: "STORED COPY", Path: "using_stored_copy"}, {Header: "MESSAGE", Path: "message"},
			})
		},
	})
}
