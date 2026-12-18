// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

// envImportMaxBytes mirrors the server's cap so an oversized file is refused before it is sent.
const envImportMaxBytes = 1 << 20

// envImportOptions are the flags of `stack env import`.
type envImportOptions struct {
	file         string
	replace      bool
	vault        []string
	noVault      bool
	linkExisting bool
	vaultScope   string
}

// envImportRow is one row of the server's preview, as the command reads it.
type envImportRow struct {
	Key           string
	Status        string
	Secret        bool
	Reference     bool
	Empty         bool
	SuggestedName string
	VaultExists   bool
	Linkable      bool
}

// parseVaultFlags reads --vault KEY[=NAME] values into an ordered key-to-name map; an empty
// name means "the suggested one".
func parseVaultFlags(values []string) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for _, v := range values {
		key, name, _ := strings.Cut(v, "=")
		key = strings.TrimSpace(key)
		if !stackEnvKey.MatchString(key) {
			return nil, usageError("--vault %q: %q is not a valid variable name", v, key)
		}
		out[key] = strings.TrimSpace(name)
	}
	return out, nil
}

func readEnvImportText(cmd *cobra.Command, path string) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		// One byte over the cap is read so oversized input is refused without being loaded whole.
		data, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), envImportMaxBytes+1))
	} else {
		var info os.FileInfo
		if info, err = os.Stat(path); err == nil && info.Size() > envImportMaxBytes {
			return "", usageError("%s is larger than 1 MiB", path)
		}
		if err == nil {
			data, err = os.ReadFile(path)
		}
	}
	if err != nil {
		return "", usageError("reading %s: %v", path, err)
	}
	if len(data) > envImportMaxBytes {
		return "", usageError("%s is larger than 1 MiB", path)
	}
	return string(data), nil
}

// parsePreviewRows reads the preview payload; values are never part of what it keeps.
func parsePreviewRows(v any) (rows []envImportRow, errs []string, vaultAllowed bool, removed []string) {
	obj, _ := v.(map[string]any)
	vaultAllowed, _ = obj["vaultAllowed"].(bool)
	for _, e := range listOfMaps(obj["errors"]) {
		errs = append(errs, fmt.Sprintf("line %v: %v", e["line"], e["code"]))
	}
	if total, ok := obj["errorsTotal"].(float64); ok && int(total) > len(errs) {
		errs = append(errs, fmt.Sprintf("and %d more", int(total)-len(errs)))
	}
	for _, k := range listOfAny(obj["removed"]) {
		if key, ok := k.(string); ok {
			removed = append(removed, key)
		}
	}
	for _, r := range listOfMaps(obj["rows"]) {
		row := envImportRow{}
		row.Key, _ = r["key"].(string)
		row.Status, _ = r["status"].(string)
		row.Secret, _ = r["secret"].(bool)
		row.Reference, _ = r["reference"].(bool)
		row.Empty, _ = r["empty"].(bool)
		row.SuggestedName, _ = r["suggestedName"].(string)
		row.VaultExists, _ = r["vaultExists"].(bool)
		row.Linkable, _ = r["vaultExistsLinkable"].(bool)
		rows = append(rows, row)
	}
	return rows, errs, vaultAllowed, removed
}

// removalNote names the variables a replace drops, at most ten, so the confirmation says what is lost.
func removalNote(removed []string) string {
	if len(removed) == 0 {
		return ""
	}
	shown := removed
	if len(shown) > 10 {
		shown = shown[:10]
	}
	note := "; removes " + strings.Join(shown, ", ")
	if len(removed) > len(shown) {
		note += fmt.Sprintf(" and %d more", len(removed)-len(shown))
	}
	return note
}

func listOfMaps(v any) []map[string]any {
	items, _ := v.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// chooseVaultRows decides which keys go to the vault: secret-looking ones by default (unless
// --no-vault), plus every --vault key, named by the flag or the server's suggestion.
func chooseVaultRows(rows []envImportRow, opts envImportOptions, vaultAllowed bool, explicit map[string]string) ([]client.StacksEnvImportVaultRow, error) {
	byKey := make(map[string]envImportRow, len(rows))
	for _, r := range rows {
		byKey[r.Key] = r
	}
	for key := range explicit {
		if _, ok := byKey[key]; !ok {
			return nil, usageError("--vault %s: the file does not define %s", key, key)
		}
	}
	if len(explicit) > 0 && !vaultAllowed {
		return nil, &Error{Code: ExitForbidden, Message: "storing values in the vault needs secrets.manage and secrets.use", Permissions: []string{"secrets.manage", "secrets.use"}}
	}
	var out []client.StacksEnvImportVaultRow
	for _, r := range rows {
		name, forced := explicit[r.Key]
		if !forced {
			if opts.noVault || !vaultAllowed || !r.Secret || r.Reference || r.Empty {
				continue
			}
		}
		link := false
		if name == "" {
			name = r.SuggestedName
			if r.VaultExists {
				if !opts.linkExisting || !r.Linkable {
					return nil, usageError("vault secret %s already exists: rename the row with --vault %s=OTHER_NAME, or pass --link-existing to link it", name, r.Key)
				}
				link = true
			}
		} else if opts.linkExisting {
			link = true
		}
		out = append(out, client.StacksEnvImportVaultRow{Key: r.Key, Name: name, Link: link})
	}
	return out, nil
}

func addStackEnvImportCommand(envCmd *cobra.Command, g *globals) {
	var opts envImportOptions
	cmd := &cobra.Command{
		Use:   "import <name> --file <path>",
		Short: "Import a .env file into a stack's environment, optionally storing credentials in the vault",
		Long: "Read a .env file (--file -, for standard input) and merge it into a stack's variables; --replace makes the\n" +
			"file the stack's whole set instead. The server parses it strictly and the command shows a preview first\n" +
			"(values are never printed); --yes skips the confirmation. Credential-looking keys are stored in the vault by\n" +
			"default under <STACK>_<KEY> and the stack keeps a ${secret:NAME} reference; --no-vault turns that off and\n" +
			"--vault KEY[=NAME] vaults any key, optionally under another name. An existing vault secret is never\n" +
			"overwritten: rename the row, or pass --link-existing to link it. Needs stacks.manage; vault rows also need\n" +
			"secrets.manage and secrets.use. The change is stored and takes effect on the next deploy.",
		Example: "  mcharbor stack env import web --file .env\n  mcharbor stack env import web --file .env --replace --vault API_KEY=WEB_PROD_API_KEY --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runEnvImport(cmd, args[0], opts)
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.file, "file", "", "the .env file to import (- for standard input)")
	f.BoolVar(&opts.replace, "replace", false, "make the file the stack's whole set, dropping other variables")
	f.StringArrayVar(&opts.vault, "vault", nil, "store KEY in the vault, optionally as KEY=NAME (repeatable)")
	f.BoolVar(&opts.noVault, "no-vault", false, "do not vault credential-looking keys automatically")
	f.BoolVar(&opts.linkExisting, "link-existing", false, "link a vault secret that already has the name instead of refusing")
	f.StringVar(&opts.vaultScope, "vault-scope", "stack", "where new vault secrets live: stack or environment")
	envCmd.AddCommand(cmd)
}

func (g *globals) runEnvImport(cmd *cobra.Command, name string, opts envImportOptions) error {
	if opts.file == "" {
		return usageError("--file is required: pass a .env path, or - for standard input")
	}
	if opts.noVault && len(opts.vault) > 0 {
		return usageError("--no-vault and --vault cannot be combined")
	}
	if opts.vaultScope != "stack" && opts.vaultScope != "environment" {
		return usageError("--vault-scope must be stack or environment")
	}
	explicit, err := parseVaultFlags(opts.vault)
	if err != nil {
		return err
	}
	text, err := readEnvImportText(cmd, opts.file)
	if err != nil {
		return err
	}
	mode := "merge"
	if opts.replace {
		mode = "replace"
	}
	p, err := g.printer()
	if err != nil {
		return err
	}

	prev, err := g.fetch(cmd, "stacksPreviewEnvImport", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.c.StacksPreviewEnvImport(ctx, name, client.StacksPreviewEnvImportJSONRequestBody{Text: text, Mode: mode, VaultScope: opts.vaultScope}, withEnv(a))
	})
	if err != nil {
		return err
	}
	rows, parseErrs, vaultAllowed, removed := parsePreviewRows(prev)
	if len(parseErrs) > 0 {
		return usageError("%s has lines that cannot be read, nothing was imported: %s", opts.file, strings.Join(parseErrs, "; "))
	}
	vaultRows, err := chooseVaultRows(rows, opts, vaultAllowed, explicit)
	if err != nil {
		return err
	}
	vaulting := make(map[string]string, len(vaultRows))
	for _, v := range vaultRows {
		vaulting[v.Key] = v.Name
	}
	if p.format == "table" {
		table := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			dest := ""
			if n, ok := vaulting[r.Key]; ok {
				dest = "vault " + n
			}
			table = append(table, map[string]any{"key": r.Key, "status": r.Status, "to": dest})
		}
		sort.SliceStable(table, func(i, j int) bool { return fmt.Sprint(table[i]["key"]) < fmt.Sprint(table[j]["key"]) })
		if err := p.List(table, []Column{{Header: "KEY", Path: "key"}, {Header: "STATUS", Path: "status"}, {Header: "STORED IN", Path: "to"}}); err != nil {
			return err
		}
	}
	note := ""
	if opts.replace {
		note = removalNote(removed)
	}
	if err := g.confirm(Disruptive, "import "+fmt.Sprintf("%d variables (%s%s)", len(rows), mode, note)+" into", name); err != nil {
		return err
	}

	v, err := g.fetch(cmd, "stacksImportEnv", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.c.StacksImportEnv(ctx, name, client.StacksImportEnvJSONRequestBody{Text: text, Mode: mode, Vault: vaultRows, VaultScope: opts.vaultScope}, withEnv(a))
	})
	if err != nil {
		return err
	}
	if p.format != "table" {
		return p.Object(v, nil)
	}
	res, _ := v.(map[string]any)
	p.Message("%s: imported (%v added, %v changed, %v unchanged, %v removed, %d vaulted, %d linked)", name,
		res["added"], res["changed"], res["unchanged"], res["removed"], len(listOfAny(res["vaulted"])), len(listOfAny(res["linked"])))
	return nil
}

func listOfAny(v any) []any {
	items, _ := v.([]any)
	return items
}
