// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// configFormats are the bundle formats the server reads and writes.
var configFormats = map[string]bool{"yaml": true, "zip": true}

// configEntryName bounds a zip entry before it becomes a path under --output-dir.
var configEntryName = regexp.MustCompile(`^[A-Za-z0-9_-]+/[A-Za-z0-9._-]+\.ya?ml$`)

// configBundle is the request body plan and apply send.
type configBundle struct {
	Format      string `json:"format"`
	Content     string `json:"content"`
	Prune       bool   `json:"prune"`
	Fingerprint string `json:"fingerprint,omitempty"`
	// AcceptWidening confirms the plan's access-widening steps were reviewed.
	AcceptWidening bool `json:"acceptWidening,omitempty"`
}

// configPlan is the slice of the server's plan the CLI reads.
type configPlan struct {
	Fingerprint string           `json:"fingerprint"`
	Steps       []map[string]any `json:"steps"`
	Summary     map[string]int   `json:"summary"`
	Warnings    []map[string]any `json:"warnings"`
}

// printPlanWarnings writes one WARNING line per plan warning to stderr, so a
// missing secret reference is seen without changing the table on stdout.
func printPlanWarnings(g *globals, warnings []map[string]any) {
	for _, w := range warnings {
		emitf(g.stderr, "WARNING: %v %v: %v references secret %v, which is not visible at its scope yet\n",
			w["kind"], w["name"], w["field"], w["secret"])
	}
}

// addConfigCommands adds `mcharbor config`: configuration as code. Export and
// runs need config_sync.view; apply needs config_sync.manage plus each touched
// kind's own manage or delete key, which the plan names per step.
func addConfigCommands(root *cobra.Command, g *globals) {
	cfg := &cobra.Command{
		Use:   "config",
		Short: "Configuration as code: export to YAML, plan an import, apply it",
		Long: "Exports update policies, alert rules, stacks, custom roles and environments (connection\n" +
			"redacted) as YAML documents, one per resource. An import is planned first: every\n" +
			"create, change and delete is listed with its field diff, and resources the files do\n" +
			"not mention are reported as unmanaged. They are deleted only with --prune. Secrets are\n" +
			"never exported; a secret field holds a ${secret:NAME} reference to the vault.",
	}
	cfg.AddCommand(configExportCommand(g), configPlanCommand(g), configApplyCommand(g), configRunsCommand(g), configGitCommand(g))
	root.AddCommand(cfg)
}

func configExportCommand(g *globals) *cobra.Command {
	var kinds []string
	var format, outFile, outDir string
	var force bool
	cmd := &cobra.Command{
		Use: "export", Short: "Write the configuration as YAML (stdout, a file, or a folder per kind)", Args: cobra.NoArgs,
		Example: "  mcharbor config export > mcharbor.yaml\n" +
			"  mcharbor config export --kind UpdatePolicy --kind AlertRule --output-file rules.yaml\n" +
			"  mcharbor config export --output-dir ./mcharbor-config",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !configFormats[format] {
				return usageError("--format must be yaml or zip")
			}
			if outDir != "" && outFile != "" {
				return usageError("pass --output-file or --output-dir, not both")
			}
			if outDir != "" {
				format = "zip"
			}
			q := url.Values{"format": {format}}
			for _, k := range kinds {
				q.Add("kind", k)
			}
			body, err := g.configDownload(cmd, q)
			if err != nil {
				return err
			}
			switch {
			case outDir != "":
				n, err := extractConfigZip(body, outDir, force)
				if err != nil {
					return err
				}
				emitf(g.stderr, "Wrote %d files to %s.\n", n, outDir)
				return nil
			case outFile != "" && outFile != "-":
				flags := os.O_CREATE | os.O_WRONLY | os.O_EXCL
				if force {
					flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
				}
				f, err := os.OpenFile(outFile, flags, 0o600)
				if err != nil {
					if os.IsExist(err) {
						return usageError("%s already exists; pass --force to overwrite it", outFile)
					}
					return usageError("creating %s: %v", outFile, err)
				}
				defer func() { warnErr(f.Close()) }()
				if _, err := f.Write(body); err != nil {
					return usageError("writing %s: %v", outFile, err)
				}
				emitf(g.stderr, "Wrote %d bytes to %s.\n", len(body), outFile)
				return nil
			default:
				if format == "zip" && stdoutIsTerminal() {
					return usageError("refusing to write a zip to a terminal; pass --output-file or --output-dir")
				}
				_, err := g.stdout.Write(body)
				return err
			}
		},
	}
	cmd.Flags().StringArrayVar(&kinds, "kind", nil, "kind to export (UpdatePolicy, AlertRule, Stack, Role, Environment); repeatable, all by default")
	cmd.Flags().StringVar(&format, "format", "yaml", "yaml (one multi-document stream) or zip (one file per resource)")
	cmd.Flags().StringVar(&outFile, "output-file", "", "file to write; - or omitted writes to stdout")
	cmd.Flags().StringVar(&outDir, "output-dir", "", "folder to write one <kind>/<name>.yaml file per resource into")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files that already exist")
	return cmd
}

// configDownload fetches an export and returns its bytes, or the server's error.
func (g *globals) configDownload(cmd *cobra.Command, q url.Values) ([]byte, error) {
	a, err := g.api()
	if err != nil {
		return nil, err
	}
	ctx, cancel := g.ctx(cmd)
	defer cancel()
	resp, err := a.rawGet(ctx, "/api/config-sync/export", q, nil)
	if err != nil {
		return nil, transportError("configSyncExport", err)
	}
	defer func() { warnErr(resp.Body.Close()) }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, transportError("configSyncExport", err)
	}
	if resp.StatusCode >= 400 {
		return nil, apiError("configSyncExport", resp, body)
	}
	return body, nil
}

// extractConfigZip writes an export zip under dir, refusing any entry whose
// name is not <kind>/<name>.yaml so a hostile archive cannot escape dir.
func extractConfigZip(raw []byte, dir string, force bool) (int, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return 0, usageError("the server's export is not a zip: %v", err)
	}
	n := 0
	for _, f := range zr.File {
		if !configEntryName.MatchString(f.Name) {
			return n, usageError("refusing unexpected entry %q in the export", f.Name)
		}
		dest := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			return n, usageError("creating %s: %v", filepath.Dir(dest), err)
		}
		rc, err := f.Open()
		if err != nil {
			return n, usageError("reading %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, 32<<20))
		warnErr(rc.Close())
		if err != nil {
			return n, usageError("reading %s: %v", f.Name, err)
		}
		flags := os.O_CREATE | os.O_WRONLY | os.O_EXCL
		if force {
			flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		}
		out, err := os.OpenFile(dest, flags, 0o600)
		if err != nil {
			if os.IsExist(err) {
				return n, usageError("%s already exists; pass --force to overwrite it", dest)
			}
			return n, usageError("creating %s: %v", dest, err)
		}
		_, werr := out.Write(data)
		warnErr(out.Close())
		if werr != nil {
			return n, usageError("writing %s: %v", dest, werr)
		}
		n++
	}
	return n, nil
}

// readConfigBundle reads -f: a .zip is sent as is, a YAML file as text, and a
// folder as every .yaml/.yml file under it joined into one stream.
func readConfigBundle(p string) (configBundle, error) {
	info, err := os.Stat(p)
	if err != nil {
		return configBundle{}, usageError("reading %s: %v", p, err)
	}
	if !info.IsDir() {
		data, err := os.ReadFile(p)
		if err != nil {
			return configBundle{}, usageError("reading %s: %v", p, err)
		}
		if strings.EqualFold(filepath.Ext(p), ".zip") {
			return configBundle{Format: "zip", Content: base64.StdEncoding.EncodeToString(data)}, nil
		}
		return configBundle{Format: "yaml", Content: string(data)}, nil
	}
	var files []string
	err = filepath.WalkDir(p, func(fp string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ext := strings.ToLower(path.Ext(d.Name()))
		if !d.IsDir() && (ext == ".yaml" || ext == ".yml") {
			files = append(files, fp)
		}
		return nil
	})
	if err != nil {
		return configBundle{}, usageError("reading %s: %v", p, err)
	}
	if len(files) == 0 {
		return configBundle{}, usageError("%s holds no .yaml files", p)
	}
	sort.Strings(files)
	var b strings.Builder
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return configBundle{}, usageError("reading %s: %v", f, err)
		}
		b.WriteString("---\n")
		b.Write(data)
		if !bytes.HasSuffix(data, []byte("\n")) {
			b.WriteString("\n")
		}
	}
	return configBundle{Format: "yaml", Content: b.String()}, nil
}

// configPlanCall posts a bundle to plan.
func configPlanCall(body []byte) apiCall {
	return func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPost, "/api/config-sync/plan", nil, body)
	}
}

// planColumns are the plan table's columns; ALLOWED false means the step is
// skipped on apply until the caller holds PERMISSION.
var planColumns = []Column{
	{Header: "ACTION", Path: "action"},
	{Header: "KIND", Path: "kind"},
	{Header: "NAME", Path: "name"},
	{Header: "ALLOWED", Path: "allowed"},
	{Header: "WIDENS", Path: "widens"},
	{Header: "PERMISSION", Path: "permission"},
	{Header: "REASON", Path: "reason"},
	{Header: "FIELD", Path: "field"},
}

func configPlanCommand(g *globals) *cobra.Command {
	var file string
	var prune bool
	cmd := &cobra.Command{
		Use: "plan", Short: "Show what importing the files would create, change and delete", Args: cobra.NoArgs,
		Long: "Changes nothing. Only kinds that appear in the files are compared, so a file of\n" +
			"roles never touches alert rules. Without --prune, resources missing from the files\n" +
			"are listed as unmanaged and left alone.",
		Example: "  mcharbor config plan -f mcharbor.yaml\n  mcharbor config plan -f ./mcharbor-config --prune -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if file == "" {
				return usageError("pass -f <file|folder>")
			}
			bundle, err := readConfigBundle(file)
			if err != nil {
				return err
			}
			bundle.Prune = prune
			body, err := json.Marshal(bundle)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "configSyncPlan", configPlanCall(body))
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			m, _ := v.(map[string]any)
			if raw, ok := m["warnings"].([]any); ok {
				var ws []map[string]any
				for _, e := range raw {
					if wm, ok := e.(map[string]any); ok {
						ws = append(ws, wm)
					}
				}
				printPlanWarnings(g, ws)
			}
			return p.List(listItemsPreferring(m, "steps"), planColumns)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "a YAML file, a zip export, or a folder of .yaml files")
	cmd.Flags().BoolVar(&prune, "prune", false, "plan deleting resources the files do not mention")
	return cmd
}

// refuseUnacceptedWidening stops an apply whose plan widens access unless the
// operator passed --accept-widening; the server refuses it anyway.
func refuseUnacceptedWidening(summary map[string]int, accept bool) error {
	if summary["widening"] > 0 && !accept {
		return usageError("the plan widens access in %d steps (an allow policy, or a weakened deny); review it with `mcharbor config plan` and pass --accept-widening", summary["widening"])
	}
	return nil
}

func configApplyCommand(g *globals) *cobra.Command {
	var file string
	var prune, acceptWidening bool
	cmd := &cobra.Command{
		Use: "apply", Short: "Plan, confirm, then apply the files (deletes only with --prune)", Args: cobra.NoArgs,
		Long: "Plans first and prints the plan, then asks. A plan that deletes anything needs\n" +
			"--confirm config, since a delete cannot be undone; otherwise --yes skips the prompt.\n" +
			"The server re-plans and refuses if anything changed since, and skips every step you\n" +
			"lack the kind's own permission for.",
		Example: "  mcharbor config apply -f mcharbor.yaml --yes\n  mcharbor config apply -f ./mcharbor-config --prune --confirm config",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if file == "" {
				return usageError("pass -f <file|folder>")
			}
			bundle, err := readConfigBundle(file)
			if err != nil {
				return err
			}
			bundle.Prune = prune
			body, err := json.Marshal(bundle)
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "configSyncPlan", configPlanCall(body))
			if err != nil {
				return err
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			var plan configPlan
			if err := json.Unmarshal(raw, &plan); err != nil {
				return err
			}
			if plan.Summary["invalid"] > 0 {
				return usageError("the plan has %d invalid documents; run `mcharbor config plan -f %s` to see them", plan.Summary["invalid"], file)
			}
			printPlanWarnings(g, plan.Warnings)
			changes := plan.Summary["create"] + plan.Summary["change"] + plan.Summary["delete"]
			if changes == 0 {
				emitln(g.stderr, "Nothing to apply.")
				return nil
			}
			if err := refuseUnacceptedWidening(plan.Summary, acceptWidening); err != nil {
				return err
			}
			bundle.AcceptWidening = acceptWidening
			emitf(g.stderr, "Plan: %d to create, %d to change, %d to delete, %d unmanaged, %d denied.\n",
				plan.Summary["create"], plan.Summary["change"], plan.Summary["delete"], plan.Summary["unmanaged"], plan.Summary["denied"])
			risk := Disruptive
			if plan.Summary["delete"] > 0 {
				risk = Irreversible
			}
			bundle.Fingerprint = plan.Fingerprint
			applyBody, err := json.Marshal(bundle)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "configSyncApply", risk, "apply", "config", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/config-sync/apply", nil, applyBody)
			})
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "a YAML file, a zip export, or a folder of .yaml files")
	cmd.Flags().BoolVar(&prune, "prune", false, "delete resources the files do not mention")
	cmd.Flags().BoolVar(&acceptWidening, "accept-widening", false, "apply steps that widen access (ABAC allow policies, weakened deny policies)")
	return cmd
}

// configRunsCommand lists the recorded applies, newest first.
func configRunsCommand(g *globals) *cobra.Command {
	var status, from, to string
	var limit int
	cmd := &cobra.Command{
		Use: "runs", Short: "List the recorded configuration applies, newest first", Args: cobra.NoArgs,
		Example: "  mcharbor config runs\n  mcharbor config runs --status failed --limit 10 -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if limit < 1 || limit > 1000 {
				return usageError("--limit must be between 1 and 1000")
			}
			q := url.Values{"per_page": {strconv.Itoa(limit)}}
			for k, v := range map[string]string{"status": status, "from": from, "to": to} {
				if v != "" {
					q.Set(k, v)
				}
			}
			return g.runList(cmd, "configSyncRuns", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/config-sync/runs", q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "WHEN", Path: "startedAt", Format: age},
				{Header: "USER", Path: "user"},
				{Header: "STATUS", Path: "status"},
				{Header: "CREATED", Path: "created"},
				{Header: "CHANGED", Path: "changed"},
				{Header: "DELETED", Path: "deleted"},
				{Header: "SKIPPED", Path: "skipped"},
				{Header: "FAILED", Path: "failed"},
				{Header: "PRUNE", Path: "prune"},
				{Header: "ERROR", Path: "error"},
			})
		},
	}
	cmd.Flags().StringVar(&status, "status", "", "only runs with this status: success, failed, refused or error")
	cmd.Flags().StringVar(&from, "from", "", "only runs that started at or after this RFC 3339 time")
	cmd.Flags().StringVar(&to, "to", "", "only runs that started at or before this RFC 3339 time")
	cmd.Flags().IntVar(&limit, "limit", 25, "how many runs to list (1-1000)")
	return cmd
}
