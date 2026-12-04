// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"
)

// addStatusPageCommands adds `mcharbor status-page`: list public status pages and
// publish or withdraw them. Reading needs status_pages.view, changing needs
// status_pages.manage.
func addStatusPageCommands(root *cobra.Command, g *globals) {
	sp := &cobra.Command{
		Use:     "status-page",
		Aliases: []string{"status-pages"},
		Short:   "Public status pages: list, publish, unpublish",
		Long: "A status page shows chosen services and their uptime at /status/<address> to anyone\n" +
			"with the link, with no login. Only pages that are published are reachable; the\n" +
			"public body carries only the names you typed for the services.",
	}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "The status pages and whether each is public", Args: cobra.NoArgs,
		Example: "  mcharbor status-page list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "statusPagesList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/status-pages", url.Values{}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "ADDRESS", Path: "slug"},
				{Header: "TITLE", Path: "title"},
				{Header: "PUBLISHED", Path: "published"},
				{Header: "UPDATED", Path: "updatedAt", Format: age},
			})
		},
	}

	toggle := func(use string, published bool, short string) *cobra.Command {
		return &cobra.Command{
			Use: use + " <address-or-id>", Short: short, Args: cobra.ExactArgs(1),
			Example: "  mcharbor status-page " + use + " main",
			RunE: func(cmd *cobra.Command, args []string) error {
				id, err := resolveStatusPage(cmd, g, args[0])
				if err != nil {
					return err
				}
				body, err := json.Marshal(map[string]bool{"published": published})
				if err != nil {
					return err
				}
				return g.runAction(cmd, "statusPagesPublish", Disruptive, use, args[0], func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPost, "/api/status-pages/"+url.PathEscape(id)+"/publish", nil, body)
				})
			},
		}
	}

	domain := &cobra.Command{
		Use:   "domain",
		Short: "Serve a status page on its own hostname: set, clear",
		Long: "A hostname is published through whichever installed plugin provides hostnames, and\n" +
			"serves only the page itself. Point the hostname at this server in DNS first.",
	}
	domainSet := &cobra.Command{
		Use: "set <address-or-id> <hostname>", Short: "Serve a status page on a hostname such as status.example.com (asks unless --yes)",
		Args:    cobra.ExactArgs(2),
		Example: "  mcharbor status-page domain set main status.example.com",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveStatusPage(cmd, g, args[0])
			if err != nil {
				return err
			}
			body, err := json.Marshal(map[string]string{"hostname": args[1]})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "statusPagesHostnameSet", Disruptive, "set", args[1], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/status-pages/"+url.PathEscape(id)+"/hostname", nil, body)
			})
		},
	}
	domainClear := &cobra.Command{
		Use: "clear <address-or-id>", Short: "Release a status page's hostname (asks unless --yes)",
		Args:    cobra.ExactArgs(1),
		Example: "  mcharbor status-page domain clear main",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveStatusPage(cmd, g, args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "statusPagesHostnameClear", Disruptive, "clear", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/status-pages/"+url.PathEscape(id)+"/hostname", nil, nil)
			})
		},
	}
	domain.AddCommand(domainSet, domainClear)

	sp.AddCommand(list,
		toggle("publish", true, "Make a status page reachable by anyone with the link (asks unless --yes)"),
		toggle("unpublish", false, "Withdraw a status page at once (asks unless --yes)"),
		domain)
	root.AddCommand(sp)
}

// resolveStatusPage maps an address or an id to the page id.
func resolveStatusPage(cmd *cobra.Command, g *globals, ref string) (string, error) {
	v, err := g.fetch(cmd, "statusPagesList", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, "/api/status-pages", url.Values{}, map[string]string{"Accept": jsonContent})
	})
	if err != nil {
		return "", err
	}
	for _, row := range listItems(v) {
		id, _ := row["id"].(string)
		slug, _ := row["slug"].(string)
		if ref == id || ref == slug {
			return id, nil
		}
	}
	return "", usageError("no status page with address or id %q", ref)
}
