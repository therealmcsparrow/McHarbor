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
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// maxSARIFDownload bounds a SARIF export; the server stops at 100000 findings.
const maxSARIFDownload = 512 << 20

// scanIDPattern bounds a scan or digest id before it becomes a path segment; the server applies its own check.
var scanIDPattern = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// scanListColumns is the `scan` table.
var scanListColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "Image", Path: "imageRef"},
	{Header: "Scanner", Path: "scanner"},
	{Header: "Status", Path: "status"},
	{Header: "Critical", Path: "criticalCount"},
	{Header: "High", Path: "highCount"},
	{Header: "Medium", Path: "mediumCount"},
	{Header: "Low", Path: "lowCount"},
	{Header: "Completed", Path: "completedAt"},
}

// digestListColumns is the `scan digest list` table.
var digestListColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "Name", Path: "name"},
	{Header: "Enabled", Path: "enabled"},
	{Header: "Cron", Path: "cron"},
	{Header: "Floor", Path: "severityFloor"},
	{Header: "Next run", Path: "nextRunAt"},
	{Header: "Last result", Path: "lastResult", Format: formatDigestResult},
}

// formatDigestResult summarises a digest's last run in one cell.
func formatDigestResult(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return "not run yet"
	}
	if msg, _ := m["error"].(string); msg != "" {
		return "failed: " + msg
	}
	if skipped, _ := m["skipped"].(string); skipped != "" {
		return "skipped: " + skipped
	}
	sent, _ := m["sent"].(float64)
	text := fmt.Sprintf("sent to %d channels", int(sent))
	if failed, _ := m["failed"].([]any); len(failed) > 0 {
		text += fmt.Sprintf(", %d failed", len(failed))
	}
	return text
}

// addScanCommands adds `mcharbor scan`: vulnerability scans, their SARIF export and scheduled digests.
// Reading needs scans.view; changing a digest needs the global scans.digests.manage.
func addScanCommands(root *cobra.Command, g *globals) {
	var fixable bool
	var status, search string
	scan := &cobra.Command{
		Use:   "scan",
		Short: "Vulnerability scans: list, SARIF export and scheduled digests",
		Args:  cobra.NoArgs,
		Long: "Lists the scans of the selected environment, newest first. --fixable keeps scans that have a\n" +
			"finding with a fixed version and counts only those findings; --fixable=false keeps the ones with\n" +
			"findings that have no fix.",
		Example: "  mcharbor scan --fixable\n  mcharbor scan --status completed --search nginx\n  mcharbor scan sarif d4kq2 --out scan.sarif",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "scansList", func(ctx context.Context, a *API) (*http.Response, error) {
				q := sbomEnvQuery(a)
				if cmd.Flags().Changed("fixable") {
					q.Set("fixable", fmt.Sprintf("%t", fixable))
				}
				if status != "" {
					q.Set("status", status)
				}
				if search != "" {
					q.Set("search", search)
				}
				return a.rawGet(ctx, "/api/scans", q, map[string]string{"Accept": jsonContent})
			}, scanListColumns)
		},
	}
	scan.Flags().BoolVar(&fixable, "fixable", false, "keep only findings with a fixed version (--fixable=false: only those without)")
	scan.Flags().StringVar(&status, "status", "", "pending, running, completed or failed")
	scan.Flags().StringVar(&search, "search", "", "substring of the image reference or scanner")

	scan.AddCommand(scanSARIFCommand(g), scanDigestCommand(g))
	root.AddCommand(scan)
}

// scanSARIFCommand is `scan sarif <id>`: download one scan as SARIF 2.1.0.
func scanSARIFCommand(g *globals) *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "sarif <scan-id>",
		Short: "Download a scan as SARIF 2.1.0",
		Long: "Writes the SARIF document of the scan to stdout, or to --out, for GitHub code scanning,\n" +
			"DefectDojo and other tools that read SARIF. Needs scans.view in the scan's environment.",
		Args:    cobra.ExactArgs(1),
		Example: "  mcharbor scan sarif d4kq2 --out scan.sarif",
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			if !scanIDPattern.MatchString(id) {
				return usageError("the scan id %q is not a scan id; list them with `mcharbor scan`", id)
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			resp, err := a.rawGet(ctx, "/api/scans/"+id+"/sarif", url.Values{}, nil)
			if err != nil || resp.StatusCode >= 400 {
				_, derr := a.do("scansSARIF", resp, err)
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
			n, err := io.Copy(w, io.LimitReader(resp.Body, maxSARIFDownload))
			if err != nil {
				return fmt.Errorf("writing SARIF: %w", err)
			}
			if out != "" {
				fmt.Fprintf(g.stderr, "%s: wrote %d bytes to %s\n", id, n, out) //nolint:errcheck // a note on stderr; the document is already written
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "", "write the document to this file instead of stdout")
	return cmd
}

// scanDigestCommand is `scan digest`: list, set and delete scheduled scan digests.
func scanDigestCommand(g *globals) *cobra.Command {
	d := &cobra.Command{
		Use:   "digest",
		Short: "Scheduled scan digests sent to notification channels",
		Long: "A digest sends the latest scan findings to the chosen channels on a schedule: what is new since\n" +
			"the last digest, totals per severity and the images with the most findings. Reading needs scans.view;\n" +
			"set and delete need scans.digests.manage.",
	}
	d.AddCommand(&cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "The scan digests, their schedule and last result", Args: cobra.NoArgs,
		Example: "  mcharbor scan digest list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "scansListDigests", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/scans/digests", sbomEnvQuery(a), map[string]string{"Accept": jsonContent})
			}, digestListColumns)
		},
	})
	d.AddCommand(scanDigestSetCommand(g), scanDigestDeleteCommand(g))
	return d
}

// digestFlags are the `scan digest set` options.
type digestFlags struct {
	name, cron, severity          string
	channels, environments        []string
	includeNew, totals, topImages bool
	fixableOnly, sendWhenEmpty    bool
	enabled                       bool
	topN                          int
}

// digestDefaults is what a new digest starts from before the flags are applied.
func digestDefaults() map[string]any {
	return map[string]any{
		"enabled": true, "environments": []string{}, "channels": []string{}, "severityFloor": "high",
		"includeNew": true, "fixableOnly": false, "includeTotals": true, "includeTopImages": true,
		"topN": 10, "sendWhenEmpty": false,
	}
}

// digestInputKeys are the fields of a stored digest that go back to the server on a change.
var digestInputKeys = []string{
	"name", "enabled", "environments", "channels", "severityFloor", "includeNew", "fixableOnly",
	"includeTotals", "includeTopImages", "topN", "sendWhenEmpty", "cron",
}

// digestBody overlays the flags the user passed onto base (a stored digest or the defaults).
func digestBody(cmd *cobra.Command, base map[string]any, f digestFlags) map[string]any {
	body := map[string]any{}
	for _, k := range digestInputKeys {
		if v, ok := base[k]; ok {
			body[k] = v
		}
	}
	set := func(flag, key string, value any) {
		if cmd.Flags().Changed(flag) {
			body[key] = value
		}
	}
	set("name", "name", f.name)
	set("cron", "cron", f.cron)
	set("severity", "severityFloor", f.severity)
	set("channel", "channels", f.channels)
	set("environment", "environments", f.environments)
	set("new", "includeNew", f.includeNew)
	set("totals", "includeTotals", f.totals)
	set("top-images", "includeTopImages", f.topImages)
	set("top-n", "topN", f.topN)
	set("fixable-only", "fixableOnly", f.fixableOnly)
	set("send-when-empty", "sendWhenEmpty", f.sendWhenEmpty)
	set("enabled", "enabled", f.enabled)
	return body
}

// findDigest returns the stored digest whose id or exact name is ref, or nil.
func findDigest(list []map[string]any, ref string) map[string]any {
	for _, d := range list {
		if id, _ := d["id"].(string); id == ref {
			return d
		}
	}
	for _, d := range list {
		if name, _ := d["name"].(string); name == ref {
			return d
		}
	}
	return nil
}

func scanDigestSetCommand(g *globals) *cobra.Command {
	var f digestFlags
	set := &cobra.Command{
		Use: "set <id|name>", Short: "Create a scan digest, or change one by id or name", Args: cobra.ExactArgs(1),
		Long: "A name that matches no digest creates one: it needs --cron and at least one --channel (a channel id,\n" +
			"see `mcharbor settings channels`). An id or name that matches changes that digest, and only the flags\n" +
			"you pass; the others stay as they are. The schedule is five-field cron and may run at most every 15\n" +
			"minutes: hourly is `0 * * * *`, daily `0 8 * * *`, weekly `0 8 * * 1`. Without --environment the\n" +
			"digest covers every environment.",
		Example: "  mcharbor scan digest set weekly --cron '0 8 * * 1' --channel c1 --severity high\n" +
			"  mcharbor scan digest set weekly --fixable-only --top-n 20\n" +
			"  mcharbor scan digest set weekly --enabled=false",
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := strings.TrimSpace(args[0])
			if ref == "" {
				return usageError("a digest id or name is required")
			}
			listed, err := g.fetch(cmd, "scansListDigests", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/scans/digests", sbomEnvQuery(a), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			stored := findDigest(listItems(listed), ref)
			base, method, path, op := digestDefaults(), http.MethodPost, "/api/scans/digests", "scansCreateDigest"
			if stored != nil {
				id, _ := stored["id"].(string)
				base, method, path, op = stored, http.MethodPut, "/api/scans/digests/"+id, "scansUpdateDigest"
			} else {
				base["name"] = ref
				if !cmd.Flags().Changed("cron") || !cmd.Flags().Changed("channel") {
					return usageError("no digest named %q: creating one needs --cron and at least one --channel", ref)
				}
			}
			raw, err := json.Marshal(digestBody(cmd, base, f))
			if err != nil {
				return err
			}
			// The operation id is chosen after the lookup so a refusal names the right permission.
			return g.runAction(cmd, op, Reversible, "save", ref, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, method, path, sbomEnvQuery(a), raw)
			})
		},
	}
	fl := set.Flags()
	fl.StringVar(&f.name, "name", "", "rename the digest")
	fl.StringVar(&f.cron, "cron", "", "five-field cron; at most every 15 minutes")
	fl.StringVar(&f.severity, "severity", "high", "lowest severity that counts: critical, high, medium or low")
	fl.StringSliceVar(&f.channels, "channel", nil, "channel id to send to; repeat or comma-separate for several")
	fl.StringSliceVar(&f.environments, "environment", nil, "environment id to cover; repeat for several, leave out for all")
	fl.BoolVar(&f.includeNew, "new", true, "include what is new since the last digest")
	fl.BoolVar(&f.totals, "totals", true, "include totals per severity")
	fl.BoolVar(&f.topImages, "top-images", true, "include the images with the most findings")
	fl.IntVar(&f.topN, "top-n", 10, "images in the top list, 1 to 100")
	fl.BoolVar(&f.fixableOnly, "fixable-only", false, "count only findings that have a fixed version")
	fl.BoolVar(&f.sendWhenEmpty, "send-when-empty", false, "send even when there is nothing to report")
	fl.BoolVar(&f.enabled, "enabled", true, "turn the digest on or off")
	return set
}

func scanDigestDeleteCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "delete <digest-id>", Aliases: []string{"rm"}, Short: "Delete a scan digest", Args: cobra.ExactArgs(1),
		Long:    "Irreversible: name the id with --confirm, or type it at the prompt. Scans and findings are not affected.",
		Example: "  mcharbor scan digest delete d4kq2 --confirm d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			if !scanIDPattern.MatchString(id) {
				return usageError("the digest id %q is not an id; list them with `mcharbor scan digest list`", id)
			}
			return g.runAction(cmd, "scansDeleteDigest", Irreversible, "delete", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/scans/digests/"+id, sbomEnvQuery(a), nil)
			})
		},
	}
}
