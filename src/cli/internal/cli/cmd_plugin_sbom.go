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

// addPluginSBOM registers `plugin sbom`, which shows the verdict the host reached on a release's SBOM. The CLI never
// verifies a signature itself: the host holds the trust list, so a script reads the same answer the Store shows.
func addPluginSBOM(pl *cobra.Command, g *globals) {
	var version string
	var verify bool
	cmd := &cobra.Command{
		Use:   "sbom <slug>",
		Short: "Show a plugin release's SBOM as verified by this McHarbor host",
		Long: "sbom asks the host to download and verify the SPDX SBOM of a catalog release (newest stable unless --version) and lists its dependencies. " +
			"With --verify it exits 1 unless the host verified the SBOM, so a pipeline can gate on it.",
		Args:    cobra.ExactArgs(1),
		Example: "  mcharbor plugin sbom comm-ntfy\n  mcharbor plugin sbom comm-ntfy --version 2026.12.01 --verify",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			query := url.Values{}
			if strings.TrimSpace(version) != "" {
				query.Set("version", strings.TrimSpace(version))
			}
			v, err := g.fetch(cmd, "appstorePluginsSbom", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/appstore/plugins/"+url.PathEscape(args[0])+"/sbom", query, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			state := render(lookup(v, "state"))
			if p.format == "table" {
				p.Message("%s %s: %s %s", args[0], render(lookup(v, "version")), state, render(lookup(v, "reason")))
				if err := p.List(listItems(lookup(v, "packages")), []Column{
					{Header: "PACKAGE", Path: "name"}, {Header: "VERSION", Path: "version"}, {Header: "PURL", Path: "purl"},
				}); err != nil {
					return err
				}
			} else if err := p.Object(v, nil); err != nil {
				return err
			}
			if verify && state != "verified" {
				why := state
				if reason := render(lookup(v, "reason")); reason != "" && reason != "-" {
					why += " (" + reason + ")"
				}
				return &Error{Code: ExitFailure, Operation: "plugin sbom", Message: "the host did not verify this SBOM: " + why}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&version, "version", "", "release to check (default: the newest stable)")
	cmd.Flags().BoolVar(&verify, "verify", false, "exit 1 unless the host verified the SBOM")
	pl.AddCommand(cmd)
}
