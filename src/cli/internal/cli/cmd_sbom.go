// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// maxSBOMDownload matches the server's 64 MiB cap on a stored document.
const maxSBOMDownload = 64 << 20

// sbomFormats maps the --format values to the server's format names.
var sbomFormats = map[string]string{"cyclonedx": "cyclonedx-json", "spdx": "spdx-json"}

// addSBOMCommands registers `mcharbor sbom` and attaches `sbom` to the
// existing `image` group, so it must run after addImageCommands.
func addSBOMCommands(root *cobra.Command, g *globals) {
	root.AddCommand(sbomCommand(g))
	for _, c := range root.Commands() {
		if c.Name() == "image" {
			c.AddCommand(imageSBOMCommand(g))
			return
		}
	}
}

// imageSBOMCommand is `mcharbor image sbom <ref>`: download the stored SBOM of
// an image in the selected environment, generating it first with --generate.
// Downloading needs scans.view; --generate needs scans.manage.
func imageSBOMCommand(g *globals) *cobra.Command {
	var format, out string
	var generate bool
	cmd := &cobra.Command{
		Use:   "sbom <ref|id>",
		Short: "Download an image's SBOM (CycloneDX or SPDX JSON)",
		Long: "Writes the stored software bill of materials of the image to stdout, or to --out.\n" +
			"--generate asks an installed scanner to produce it first, replacing any stored\n" +
			"document of the same image and format. SPDX needs a scanner that emits it (Trivy).",
		Args: cobra.ExactArgs(1),
		Example: "  mcharbor image sbom nginx:1.27 --format cyclonedx --generate > nginx.cdx.json\n" +
			"  mcharbor image sbom nginx:1.27 --format spdx --env prod --out nginx.spdx.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			wire, ok := sbomFormats[strings.ToLower(format)]
			if !ok {
				return usageError("--format must be cyclonedx or spdx")
			}
			ref := strings.TrimSpace(args[0])
			if ref == "" {
				return usageError("an image reference is required")
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			if generate {
				if err := g.confirm(Reversible, "generate an SBOM for", ref); err != nil {
					return err
				}
				body, err := json.Marshal(map[string]string{"imageRef": ref, "format": wire})
				if err != nil {
					return err
				}
				resp, err := a.rawRequest(ctx, http.MethodPost, "/api/scans/sbom", sbomEnvQuery(a), body)
				if _, err := a.do("scansGenerateSBOM", resp, err); err != nil {
					return err
				}
			}
			return g.downloadSBOM(ctx, a, ref, wire, out)
		},
	}
	cmd.Flags().StringVar(&format, "format", "cyclonedx", "cyclonedx or spdx")
	cmd.Flags().StringVar(&out, "out", "", "write the document to this file instead of stdout")
	cmd.Flags().BoolVar(&generate, "generate", false, "generate (or regenerate) the SBOM before downloading it; needs scans.manage")
	return cmd
}

func sbomEnvQuery(a *API) url.Values {
	q := url.Values{}
	if env := a.env(); env != nil && *env != "" {
		q.Set("env", *env)
	}
	return q
}

// downloadSBOM streams the stored document. An error answer is JSON and goes
// through the shared decoder so a 403 names the missing permission.
func (g *globals) downloadSBOM(ctx context.Context, a *API, ref, format, out string) error {
	q := sbomEnvQuery(a)
	q.Set("image", ref)
	q.Set("format", format)
	resp, err := a.rawGet(ctx, "/api/scans/sbom/document", q, nil)
	if err != nil || resp.StatusCode >= 400 {
		_, derr := a.do("scansSBOMDocument", resp, err)
		return derr
	}
	defer func() { warnErr(resp.Body.Close()) }()
	w := g.stdout
	if out != "" {
		f, err := os.Create(out)
		if err != nil {
			return usageError("creating %s: %v", out, err)
		}
		defer func() { warnErr(f.Close()) }()
		w = f
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, maxSBOMDownload))
	if err != nil {
		return fmt.Errorf("writing SBOM: %w", err)
	}
	if out != "" {
		fmt.Fprintf(g.stderr, "%s: wrote %d bytes to %s\n", ref, n, out) //nolint:errcheck // a note on stderr; the document is already written
	}
	return nil
}

// sbomCommand is `mcharbor sbom`: fleet-wide questions over the stored SBOMs.
func sbomCommand(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "sbom",
		Short: "Search the stored SBOMs across every environment you can read",
	}
	var below string
	search := &cobra.Command{
		Use:   "search <package>",
		Short: "Which environments and containers run a package (optionally below a version)",
		Long: "Matches package names case-insensitively as a substring. --below keeps only\n" +
			"versions that sort before the given one. An image with no running container is\n" +
			"listed with an empty CONTAINERS column; environments that could not be listed\n" +
			"are reported on stderr. Needs scans.view.",
		Args:    cobra.ExactArgs(1),
		Example: "  mcharbor sbom search log4j-core --below 2.17.1\n  mcharbor sbom search openssl -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			q := url.Values{"q": {args[0]}}
			if below != "" {
				q.Set("below", below)
			}
			v, err := g.fetch(cmd, "scansSBOMSearch", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/scans/sbom/search", q, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			m, ok := v.(map[string]any)
			if !ok {
				return p.Object(v, nil)
			}
			if un, ok := m["unreachable"].([]any); ok && len(un) > 0 {
				fmt.Fprintf(g.stderr, "warning: could not list containers in %d environment(s): %v\n", len(un), un) //nolint:errcheck // a warning on stderr must not fail the search
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			hits, _ := m["hits"].([]any)
			return p.List(sbomRows(hits), []Column{
				{Header: "PACKAGE", Path: "name"},
				{Header: "VERSION", Path: "version"},
				{Header: "TYPE", Path: "type"},
				{Header: "IMAGE", Path: "imageRef"},
				{Header: "DIGEST", Path: "imageDigest", Format: shortID},
				{Header: "CONTAINERS", Path: "where"},
			})
		},
	}
	search.Flags().StringVar(&below, "below", "", "only versions that sort before this one")
	root.AddCommand(search)
	return root
}

// sbomRows flattens each hit's containers into one "env/container" column.
func sbomRows(hits []any) []map[string]any {
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		m, ok := h.(map[string]any)
		if !ok {
			continue
		}
		var where []string
		cs, _ := m["containers"].([]any)
		for _, c := range cs {
			cm, _ := c.(map[string]any)
			where = append(where, fmt.Sprintf("%v/%v", cm["environmentName"], cm["containerName"]))
		}
		row := map[string]any{}
		for k, v := range m {
			row[k] = v
		}
		row["where"] = strings.Join(where, ", ")
		out = append(out, row)
	}
	return out
}
