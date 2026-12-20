// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// importSessionColumns are the columns of `import list`.
var importSessionColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "SOURCE", Path: "sourceKind"},
	{Header: "LABEL", Path: "sourceLabel"},
	{Header: "VERSION", Path: "version"},
	{Header: "ITEMS", Path: "itemCount"},
	{Header: "STATUS", Path: "status"},
	{Header: "EXPIRES", Path: "expiresAt"},
}

// importItemColumns are the columns of `import show`.
var importItemColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "KIND", Path: "kind"},
	{Header: "NAME", Path: "name"},
	{Header: "TARGET", Path: "targetEnvironmentId"},
	{Header: "PROVIDER", Path: "choices.provider"},
	{Header: "DECISION", Path: "decision"},
	{Header: "STATE", Path: "state"},
	{Header: "ERROR", Path: "lastErrorMessage"},
}

// addImportCommands adds `mcharbor import`: scan Portainer, Dockge or Arcane into a review
// session, inspect it, apply it with the review's defaults, or discard it. Every route needs
// imports.manage; apply also needs the keys of what it creates. Nothing is ever deployed:
// `mcharbor stack up` starts an imported stack.
func addImportCommands(root *cobra.Command, g *globals) {
	ix := &cobra.Command{
		Use:   "import",
		Short: "Import stacks and registries from Portainer, Dockge or Arcane",
		Long: "Moves stacks from another tool into McHarbor in three steps: scan reads the source into a\n" +
			"review session that expires after 24 hours, show lists every stack with its findings, and\n" +
			"apply creates the stacks (stopped) and registries with every credential in the vault.\n" +
			"Nothing is started; deploy each stack with `mcharbor stack up`. Change a review\n" +
			"choice (target environment, name, mounts, vault rows) in the web UI under Stacks → Import.\n" +
			"Every command needs imports.manage. A Dockge or Arcane session belongs to the environment it\n" +
			"was read from: pass that --env to list, show, apply or discard it. A Portainer session belongs\n" +
			"to no environment and needs the global grant.",
	}
	ix.AddCommand(importScanCommand(g), importListCommand(g), importShowCommand(g), importApplyCommand(g), importDiscardCommand(g))
	root.AddCommand(ix)
}

func importScanCommand(g *globals) *cobra.Command {
	var (
		tokenStdin, passwordStdin, hostFolder bool
		roots                                 []string
		depth                                 int
		caFile, secretKeyFile                 string
	)
	c := &cobra.Command{
		Use:   "scan <dockge|arcane|portainer|portainer-backup> [url|file]",
		Short: "Read a source into a new review session",
		Long: "dockge and arcane find the tool's container on --env and read its stacks folders through\n" +
			"read-only helpers; --root reads a host folder directly (for a tool that is gone) and is\n" +
			"audited. portainer reads a Portainer 2.x API: the access token comes from stdin with\n" +
			"--token-stdin or a no-echo prompt, is used for this scan only and never stored.\n" +
			"portainer-backup uploads a backup file (at most 256 MiB): its password comes from stdin\n" +
			"with --password-stdin or a prompt, and an encrypted portainer.edb needs the content of\n" +
			"Portainer's secret key file through --secret-key-file.",
		Example: "  mcharbor import scan dockge --env homelab\n" +
			"  mcharbor import scan arcane --env homelab --root /srv/projects --depth 2\n" +
			"  mcharbor import scan portainer https://portainer.lan:9443 --token-stdin < token.txt\n" +
			"  mcharbor import scan portainer-backup portainer-backup.tar.gz.encrypted --password-stdin < pw.txt",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := args[0]
			switch kind {
			case "dockge", "arcane":
				if len(args) != 1 {
					return usageError("%s takes no argument; give folders with --root", kind)
				}
				body, err := json.Marshal(map[string]any{"roots": roots, "depth": depth, "hostFolder": hostFolder})
				if err != nil {
					return err
				}
				return importPrintSession(g, cmd, "importsScanFolder", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPost, "/api/imports/scan/"+kind, a.envQuery(), body)
				})
			case "portainer":
				if len(args) != 2 {
					return usageError("portainer needs the Portainer URL")
				}
				token, err := readSecret(g, tokenStdin, "Portainer access token: ")
				if err != nil {
					return err
				}
				req := map[string]any{"url": args[1], "token": token}
				if caFile != "" {
					pem, err := os.ReadFile(caFile) //nolint:gosec // the operator names the CA file
					if err != nil {
						return usageError("reading %s: %v", caFile, err)
					}
					req["caPem"] = string(pem)
				}
				body, err := json.Marshal(req)
				if err != nil {
					return err
				}
				return importPrintSession(g, cmd, "importsScanPortainer", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPost, "/api/imports/scan/portainer", nil, body)
				})
			case "portainer-backup":
				if len(args) != 2 {
					return usageError("portainer-backup needs the backup file")
				}
				return importScanBackup(g, cmd, args[1], passwordStdin, secretKeyFile)
			}
			return usageError("unknown source %q: use dockge, arcane, portainer or portainer-backup", kind)
		},
	}
	c.Flags().BoolVar(&tokenStdin, "token-stdin", false, "read the Portainer access token from stdin")
	c.Flags().BoolVar(&passwordStdin, "password-stdin", false, "read the backup password from stdin")
	c.Flags().StringVar(&secretKeyFile, "secret-key-file", "", "file holding Portainer's secret key, for an encrypted portainer.edb")
	c.Flags().StringVar(&caFile, "ca-file", "", "PEM file of the CA that signed Portainer's certificate")
	c.Flags().StringSliceVar(&roots, "root", nil, "host folder to read instead of the detected one (repeatable)")
	c.Flags().BoolVar(&hostFolder, "host-folder", false, "read --root without looking for the tool's container")
	c.Flags().IntVar(&depth, "depth", 0, "Arcane only: how deep project folders sit below a root (1-5)")
	return c
}

// importScanBackup streams the backup file as a multipart upload; the password is read once and
// asked for only when the file does not start like a plain gzip archive.
func importScanBackup(g *globals, cmd *cobra.Command, file string, passwordStdin bool, secretKeyFile string) error {
	st, err := os.Stat(file)
	if err != nil || !st.Mode().IsRegular() {
		return usageError("%s is not a readable file", file)
	}
	password := ""
	if passwordStdin || !isPlainGzip(file) {
		if password, err = readSecret(g, passwordStdin, "Backup password: "); err != nil {
			return err
		}
	}
	secretKey := ""
	if secretKeyFile != "" {
		b, err := os.ReadFile(secretKeyFile) //nolint:gosec // the operator names the key file
		if err != nil {
			return usageError("reading %s: %v", secretKeyFile, err)
		}
		secretKey = string(b)
	}
	return importPrintSession(g, cmd, "importsScanPortainerBackup", func(ctx context.Context, a *API) (*http.Response, error) {
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() { pw.CloseWithError(writeBackupParts(mw, file, password, secretKey)) }()
		resp, err := a.rawUpload(ctx, http.MethodPost, "/api/imports/scan/portainer-backup", url.Values{}, mw.FormDataContentType(), pr)
		warnErr(pr.Close())
		return resp, err
	})
}

// isPlainGzip reports whether the file starts with the gzip magic, which an unencrypted backup does.
func isPlainGzip(file string) bool {
	f, err := os.Open(file) //nolint:gosec // the operator names the backup file
	if err != nil {
		return false
	}
	defer warnErr(f.Close())
	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil {
		return false
	}
	return head[0] == 0x1f && head[1] == 0x8b
}

// writeBackupParts writes the small fields first, then streams the file.
func writeBackupParts(mw *multipart.Writer, file, password, secretKey string) error {
	if password != "" {
		if err := mw.WriteField("password", password); err != nil {
			return err
		}
	}
	if secretKey != "" {
		if err := mw.WriteField("secretKey", secretKey); err != nil {
			return err
		}
	}
	part, err := mw.CreateFormFile("file", filepath.Base(file))
	if err != nil {
		return err
	}
	f, err := os.Open(file) //nolint:gosec // the operator names the backup file
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f)
	warnErr(f.Close())
	if err != nil {
		return fmt.Errorf("reading %s: %w", file, err)
	}
	return mw.Close()
}

// importPrintSession runs a scan and prints the new session's id and counts.
func importPrintSession(g *globals, cmd *cobra.Command, op string, call apiCall) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	v, err := g.fetch(cmd, op, call)
	if err != nil {
		return err
	}
	if p.format != "table" {
		return p.Object(v, nil)
	}
	p.Message("Session %s: %s items from %s %s. Review with `mcharbor import show %s`.",
		render(lookup(v, "id")), render(lookup(v, "itemCount")), render(lookup(v, "sourceKind")), render(lookup(v, "version")), render(lookup(v, "id")))
	return nil
}

func importListCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List import sessions", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "importsList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodGet, "/api/imports", a.envQuery(), nil)
			}, importSessionColumns)
		},
	}
}

func importShowCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "show <session>", Short: "List a session's stacks and registries with their state", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "importsGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodGet, "/api/imports/"+url.PathEscape(args[0]), a.envQuery(), nil)
			})
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			items, _ := lookup(v, "items").([]any)
			rows := make([]map[string]any, 0, len(items))
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					rows = append(rows, m)
				}
			}
			if err := p.List(rows, importItemColumns); err != nil {
				return err
			}
			for _, it := range items {
				printImportFindings(g, it)
			}
			return nil
		},
	}
}

// printImportFindings writes each item's warnings and blockers to stderr, one line each.
func printImportFindings(g *globals, item any) {
	findings, _ := lookup(item, "findings").([]any)
	for _, f := range findings {
		sev := render(lookup(f, "severity"))
		if sev == "info" {
			continue
		}
		line := render(lookup(item, "name")) + ": " + render(lookup(f, "code"))
		if svc := render(lookup(f, "service")); svc != "" {
			line += " [" + svc + "]"
		}
		if d := render(lookup(f, "detail")); d != "" {
			line += ": " + d
		}
		emitf(g.stderr, "%s: %s\n", sev, line)
	}
}

func importApplyCommand(g *globals) *cobra.Command {
	var stacks []string
	c := &cobra.Command{
		Use:   "apply <session>",
		Short: "Create the approved stacks (stopped) and registries with the review's choices",
		Long: "Creates every approved item of the session, or only the ones named with --stack, using the\n" +
			"choices saved in the review: credential-looking values go to the vault, bind mounts point\n" +
			"at the original folder. Each stack is all or nothing. Nothing is started. Needs\n" +
			"stacks.manage on each target, secrets.manage and secrets.use for vault rows, and\n" +
			"registry.manage for registries. A Swarm or Kubernetes stack is recorded, not deployed, in the\n" +
			"plugin chosen in the review (PROVIDER in `import show`, with its cluster and namespace), and\n" +
			"needs that plugin's own import key instead of stacks.manage.",
		Example: "  mcharbor import apply c9k2l\n  mcharbor import apply c9k2l --stack web --stack db",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			if err := g.confirm(Reversible, "apply", args[0]); err != nil {
				return err
			}
			body, err := json.Marshal(map[string]any{"items": stacks})
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "importsApply", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/imports/"+url.PathEscape(args[0])+"/apply", a.envQuery(), body)
			})
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			results, _ := lookup(v, "results").([]any)
			failed, compose := 0, 0
			for _, r := range results {
				name := render(lookup(r, "name"))
				if ok, _ := lookup(r, "ok").(bool); ok {
					if provider := render(lookup(r, "provider")); provider != "" {
						p.Message("%s %s: recorded in %s as %s, not deployed", render(lookup(r, "kind")), name, provider, render(lookup(r, "stack")))
						continue
					}
					if render(lookup(r, "kind")) == "stack" {
						compose++
					}
					p.Message("%s %s: created (vault: %s)", render(lookup(r, "kind")), name, joinRendered(asSlice(lookup(r, "secrets"))))
					continue
				}
				failed++
				msg := render(lookup(r, "message"))
				if d := render(lookup(r, "detail")); d != "" {
					msg += " (" + d + ")"
				}
				emitf(g.stderr, "%s %s: %s\n", render(lookup(r, "kind")), name, msg)
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d items were not imported", failed, len(results))
			}
			if compose > 0 {
				p.Message("Nothing was started. Deploy each stack with `mcharbor stack up <name>`.")
			} else if len(results) > 0 {
				p.Message("Nothing was started.")
			}
			return nil
		},
	}
	c.Flags().StringSliceVar(&stacks, "stack", nil, "apply only this stack or registry (name or item id; repeatable)")
	return c
}

func importDiscardCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "discard <session>", Short: "Discard a session and purge its staged files and credentials (irreversible)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "importsDiscard", Irreversible, "discard", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/imports/"+url.PathEscape(strings.TrimSpace(args[0])), a.envQuery(), nil)
			})
		},
	}
}
