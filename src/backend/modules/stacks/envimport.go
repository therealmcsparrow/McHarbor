// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/envredact"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Import modes and row states a .env import reports.
const (
	EnvImportModeMerge   = "merge"
	EnvImportModeReplace = "replace"

	EnvStatusNew       = "new"
	EnvStatusChanged   = "changed"
	EnvStatusUnchanged = "unchanged"

	// EnvVaultScopeStack and EnvVaultScopeEnvironment are where a vaulted value lands.
	EnvVaultScopeStack       = "stack"
	EnvVaultScopeEnvironment = "environment"
)

var (
	// ErrEnvImportInvalid means the text has lines the parser refused; nothing was imported.
	ErrEnvImportInvalid = errors.New("stacks: .env text has invalid lines")
	// ErrEnvImportMode means the import mode is neither merge nor replace.
	ErrEnvImportMode = errors.New("stacks: unknown .env import mode")
	// ErrEnvImportVaultDenied means vault rows were asked for without secrets.manage and secrets.use.
	ErrEnvImportVaultDenied = errors.New("stacks: vault rows need secrets.manage and secrets.use")
	// ErrEnvImportVaultInvalid means a vault row names an unknown key, a bad secret name, an empty value or a repeated name.
	ErrEnvImportVaultInvalid = errors.New("stacks: invalid vault row")
	// ErrEnvImportVaultExists means a vault name is taken and the row did not ask to link it.
	ErrEnvImportVaultExists = errors.New("stacks: vault secret already exists")
	// ErrEnvImportVaultDiffers means a link row's value differs from the existing secret's and the
	// row did not set acceptDifferent. The error names the key and the secret, never a value.
	ErrEnvImportVaultDiffers = errors.New("stacks: the value differs from the vault secret it would link")
	// ErrEnvImportStackNotFound means the stack is not a managed stack.
	ErrEnvImportStackNotFound = errors.New("stacks: stack not found")
	// ErrEnvImportSecretRef means a plain value references a vault secret the caller may not use, or that cannot be found.
	ErrEnvImportSecretRef = errors.New("stacks: value references a vault secret the caller may not use")
)

// Diagnostic codes of the row checks an import makes beyond parsing.
const (
	envDiagMaskedValue   = "masked_value"
	envDiagSecretDenied  = "secret_reference_denied"
	envDiagSecretUnknown = "secret_reference_unknown"
)

const secretRefPrefix = "${secret:"

// secretRefNames lists the well-formed secret names a value references. An escaped
// reference is counted too: over-refusing is the safe direction for a permission check.
func secretRefNames(value string) []string {
	var names []string
	seen := map[string]bool{}
	for rest := value; ; {
		i := strings.Index(rest, secretRefPrefix)
		if i < 0 {
			return names
		}
		rest = rest[i+len(secretRefPrefix):]
		end := strings.IndexByte(rest, '}')
		if end < 0 {
			return names
		}
		if name := rest[:end]; secrets.ValidateName(name) == nil && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
}

// checkRows settles every imported value before anything is written. A value equal to the
// mask sentinel keeps the stored value (the way PUT does) and is refused when nothing is
// stored or the row goes to the vault, so the bullets never replace a credential. A plain
// value that references a vault secret needs secrets.use at that secret's scope, the check
// linking makes, so an import cannot reach a secret its caller may not use.
func (s *Service) checkRows(ctx context.Context, envID, stack string, entries []EnvEntry, stored map[string]string, vaultKeys map[string]bool, authz EnvImportAuth) (map[string]string, []EnvDiagnostic, error) {
	values := make(map[string]string, len(entries))
	var diags []EnvDiagnostic
	usable := map[string]bool{}
	for _, e := range entries {
		if e.Value == EnvMaskSentinel {
			previous, ok := stored[e.Key]
			if !ok || vaultKeys[e.Key] {
				diags = append(diags, EnvDiagnostic{Line: e.Line, Code: envDiagMaskedValue, Key: e.Key})
				continue
			}
			values[e.Key] = previous
			continue
		}
		values[e.Key] = e.Value
		if vaultKeys[e.Key] {
			continue
		}
		for _, name := range secretRefNames(e.Value) {
			ok, known := usable[name]
			if !known {
				sec, err := s.vaultSecret(ctx, envID, stack, name)
				if err != nil {
					return nil, nil, err
				}
				switch {
				case sec == nil:
					diags = append(diags, EnvDiagnostic{Line: e.Line, Code: envDiagSecretUnknown, Key: e.Key})
					usable[name] = false
					continue
				case authz.Use == nil:
					ok = false
				default:
					var uerr error
					if ok, uerr = s.mayUseSecret(ctx, authz, sec); uerr != nil {
						return nil, nil, uerr
					}
				}
				usable[name] = ok
			}
			if !ok {
				diags = append(diags, EnvDiagnostic{Line: e.Line, Code: envDiagSecretDenied, Key: e.Key})
			}
		}
	}
	return values, diags, nil
}

// SecretVault is the part of the vault an import writes through; *secrets.Service satisfies it.
type SecretVault interface {
	Create(ctx context.Context, userID, envID string, req secrets.CreateRequest) (*secrets.Secret, string, error)
	Delete(ctx context.Context, id string, force bool) error
	List(ctx context.Context, filter secrets.ListFilter, page, perPage int) ([]secrets.Secret, int, error)
	ValueEquals(ctx context.Context, id, candidate string) (bool, error)
	Authorize(ctx context.Context, req secrets.AccessRequest) error
}

// mayUseSecret is the import's use check: authz.Use answers secrets.use where the secret lives,
// then the vault's Authorize answers the folder grants for the signed-in caller.
func (s *Service) mayUseSecret(ctx context.Context, authz EnvImportAuth, sec *secrets.Secret) (bool, error) {
	if authz.Use == nil {
		return false, nil
	}
	target := ""
	if sec.EnvironmentID != nil {
		target = *sec.EnvironmentID
	}
	ok, err := authz.Use(ctx, target)
	if err != nil {
		return false, fmt.Errorf("checking secrets.use: %w", err)
	}
	if !ok || s.vault == nil {
		return ok, nil
	}
	userID := ""
	if user := auth.UserFromContext(ctx); user != nil {
		userID = user.ID
	}
	err = s.vault.Authorize(ctx, secrets.AccessRequest{UserID: userID, Secret: sec, Action: secrets.ActionUse, RoleChecked: true})
	if errors.Is(err, secrets.ErrAccessDenied) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking the secret's folder grants: %w", err)
	}
	return true, nil
}

// SetSecretVault overrides the vault an import writes to; for tests and external adapters.
func (s *Service) SetSecretVault(v SecretVault) { s.vault = v }

// EnvImportVaultRow asks that one imported key be stored in the vault under Name.
// Link points the row at an existing secret of that name instead of creating one; a link whose
// secret holds a different value is refused unless AcceptDifferent says the secret's value wins.
type EnvImportVaultRow struct {
	Key             string `json:"key"`
	Name            string `json:"name"`
	Link            bool   `json:"link"`
	AcceptDifferent bool   `json:"acceptDifferent,omitempty"`
}

// EnvImportRequest is the body of the preview and apply endpoints.
type EnvImportRequest struct {
	Text       string              `json:"text"`
	Mode       string              `json:"mode"`
	VaultScope string              `json:"vaultScope"`
	Vault      []EnvImportVaultRow `json:"vault"`
}

// EnvImportRow is one parsed variable as the preview shows it. A secret-looking value is
// never carried: Value is the mask and Masked is true.
type EnvImportRow struct {
	Key           string `json:"key"`
	Line          int    `json:"line"`
	Status        string `json:"status"`
	Secret        bool   `json:"secret"`
	Masked        bool   `json:"masked"`
	Value         string `json:"value"`
	SuggestedName string `json:"suggestedName"`
	// Reference is true when the value already holds a ${secret:NAME} reference, so there is nothing to vault.
	Reference bool `json:"reference"`
	// Empty is true for KEY=, which the vault cannot hold.
	Empty       bool `json:"empty"`
	VaultExists bool `json:"vaultExists"`
	// VaultExistsLinkable is false when the existing secret is host-managed and cannot be linked.
	VaultExistsLinkable bool `json:"vaultExistsLinkable"`
}

// EnvImportPreview is what POST .../env-vars/import/preview returns.
type EnvImportPreview struct {
	Rows     []EnvImportRow  `json:"rows"`
	Warnings []EnvDiagnostic `json:"warnings"`
	Errors   []EnvDiagnostic `json:"errors"`
	// ErrorsTotal and WarningsTotal count every finding; the lists keep the first 100 of each.
	ErrorsTotal   int `json:"errorsTotal"`
	WarningsTotal int `json:"warningsTotal"`
	// Removed lists the stored keys a replace would drop.
	Removed []string `json:"removed"`
	// VaultAllowed tells the dialog whether the caller may vault rows at all.
	VaultAllowed bool `json:"vaultAllowed"`
}

// EnvImportResult is the outcome of an apply: counts and names only, never values.
type EnvImportResult struct {
	Mode       string   `json:"mode"`
	Added      int      `json:"added"`
	Changed    int      `json:"changed"`
	Unchanged  int      `json:"unchanged"`
	Removed    int      `json:"removed"`
	Vaulted    []string `json:"vaulted"`
	Linked     []string `json:"linked"`
	VaultScope string   `json:"vaultScope,omitempty"`
}

// EnvImportAuth carries what the handler decided about the caller. Vault means
// secrets.manage and secrets.use at the stack's environment; Use answers secrets.use at
// another environment ("" is global) for linking a secret that lives there.
type EnvImportAuth struct {
	Vault bool
	Use   func(ctx context.Context, envID string) (bool, error)
}

var vaultNameUnsafe = regexp.MustCompile(`[^A-Z0-9_]+`)

// EnvVaultName is the default vault secret name for a key: <STACK>_<KEY>, uppercased and
// made valid for the vault's name grammar.
func EnvVaultName(stack, key string) string {
	name := vaultNameUnsafe.ReplaceAllString(strings.ToUpper(stack+"_"+key), "_")
	name = strings.Trim(name, "_")
	if name == "" || name[0] < 'A' || name[0] > 'Z' {
		name = "V_" + name
	}
	if len(name) > 64 {
		name = name[:64]
	}
	return strings.TrimRight(name, "_")
}

// maskedForImport reports whether a row's value must not leave the server.
func (s *Service) maskedForImport(key, value string) bool {
	return looksSecret(key) || envredact.Policy{Pinned: s.pinned}.Withhold(key, value)
}

func envStatus(stored map[string]string, key, value string) string {
	prev, ok := stored[key]
	switch {
	case !ok:
		return EnvStatusNew
	case prev != value:
		return EnvStatusChanged
	}
	return EnvStatusUnchanged
}

func parseForImport(text string) (*EnvParse, error) {
	parsed, err := ParseDotEnv([]byte(text))
	if err != nil {
		return nil, err
	}
	return parsed, nil
}

// vaultSecret finds the secret an import name would collide with: one visible from this
// stack (its own stack scope, its environment, or global).
func (s *Service) vaultSecret(ctx context.Context, envID, stack, name string) (*secrets.Secret, error) {
	if s.vault == nil {
		return nil, nil
	}
	found, _, err := s.vault.List(ctx, secrets.ListFilter{EnvironmentID: envID, IncludeSystem: true, Search: name}, 1, 1000)
	if err != nil {
		return nil, fmt.Errorf("looking up vault secret: %w", err)
	}
	for i := range found {
		sec := found[i]
		if sec.Name != name {
			continue
		}
		if sec.Scope == secrets.ScopeStack && (sec.StackName == nil || *sec.StackName != stack) {
			continue
		}
		return &sec, nil
	}
	return nil, nil
}

// PreviewEnvImport parses the text and reports each row against the stack's stored
// values. Secret-looking values come back masked.
func (s *Service) PreviewEnvImport(ctx context.Context, name string, req EnvImportRequest, authz EnvImportAuth) (*EnvImportPreview, error) {
	parsed, err := parseForImport(req.Text)
	if err != nil {
		return nil, err
	}
	st, err := s.ByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, ErrEnvImportStackNotFound
	}
	stored, err := s.loadEnvVars(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	envID := ""
	if st.EnvironmentID != nil {
		envID = *st.EnvironmentID
	}

	// The preview does not know which rows will be vaulted, so every row is checked as a plain one.
	values, rowDiags, err := s.checkRows(ctx, envID, name, parsed.Entries, stored, nil, authz)
	if err != nil {
		return nil, err
	}
	out := &EnvImportPreview{
		Rows:          make([]EnvImportRow, 0, len(parsed.Entries)),
		Warnings:      nonNilDiag(parsed.Warnings),
		WarningsTotal: parsed.WarningTotal,
		Removed:       []string{},
		VaultAllowed:  authz.Vault,
	}
	out.Errors, out.ErrorsTotal = mergeDiags(parsed.Errors, parsed.ErrorTotal, rowDiags)
	skipped := map[string]bool{}
	for _, d := range rowDiags {
		if d.Code == envDiagMaskedValue {
			skipped[d.Key] = true
		}
	}
	imported := map[string]struct{}{}
	for _, e := range parsed.Entries {
		imported[e.Key] = struct{}{}
		status := EnvStatusUnchanged
		if !skipped[e.Key] {
			status = envStatus(stored, e.Key, values[e.Key])
		}
		row := EnvImportRow{
			Key: e.Key, Line: e.Line, Status: status,
			Secret: looksSecret(e.Key), Value: e.Value, SuggestedName: EnvVaultName(name, e.Key),
			Reference: secrets.ContainsReference(e.Value), Empty: e.Value == "",
		}
		if s.maskedForImport(e.Key, e.Value) {
			row.Secret, row.Masked, row.Value = true, true, EnvMaskSentinel
			existing, err := s.vaultSecret(ctx, envID, name, row.SuggestedName)
			if err != nil {
				return nil, err
			}
			if existing != nil {
				row.VaultExists, row.VaultExistsLinkable = true, !existing.System
			}
		}
		out.Rows = append(out.Rows, row)
	}
	for key := range stored {
		if _, ok := imported[key]; !ok {
			out.Removed = append(out.Removed, key)
		}
	}
	sort.Strings(out.Removed)
	return out, nil
}

// mergeDiags appends row findings to the parser's, keeps the first EnvImportMaxDiagnostics
// and returns how many there are in all.
func mergeDiags(parsed []EnvDiagnostic, parsedTotal int, rows []EnvDiagnostic) ([]EnvDiagnostic, int) {
	out := make([]EnvDiagnostic, 0, len(parsed)+len(rows))
	out = append(out, parsed...)
	out = append(out, rows...)
	total := parsedTotal + len(rows)
	if len(out) > EnvImportMaxDiagnostics {
		out = out[:EnvImportMaxDiagnostics]
	}
	return out, total
}

func nonNilDiag(d []EnvDiagnostic) []EnvDiagnostic {
	if d == nil {
		return []EnvDiagnostic{}
	}
	return d
}

// EnvImportInvalidLines renders the refused lines as "line N: code", values never included.
// It names at most EnvImportMaxDiagnostics lines and counts the rest.
func EnvImportInvalidLines(errs []EnvDiagnostic, total int) string {
	shown := errs
	if len(shown) > EnvImportMaxDiagnostics {
		shown = shown[:EnvImportMaxDiagnostics]
	}
	parts := make([]string, 0, len(shown)+1)
	for _, d := range shown {
		parts = append(parts, fmt.Sprintf("line %d: %s", d.Line, d.Code))
	}
	if total > len(shown) {
		parts = append(parts, fmt.Sprintf("and %d more", total-len(shown)))
	}
	return strings.Join(parts, "; ")
}

// plannedVault is one vault row after validation.
type plannedVault struct {
	row    EnvImportVaultRow
	value  string
	linked *secrets.Secret
}

// ImportEnv applies a .env import to a managed stack. Vault rows create their secrets
// first; if anything after that fails, every secret this call created is deleted again,
// so the import is all or nothing.
func (s *Service) ImportEnv(ctx context.Context, userID, name string, req EnvImportRequest, authz EnvImportAuth) (*EnvImportResult, error) {
	mode := req.Mode
	if mode == "" {
		mode = EnvImportModeMerge
	}
	if mode != EnvImportModeMerge && mode != EnvImportModeReplace {
		return nil, ErrEnvImportMode
	}
	parsed, err := parseForImport(req.Text)
	if err != nil {
		return nil, err
	}
	if len(parsed.Errors) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrEnvImportInvalid, EnvImportInvalidLines(parsed.Errors, parsed.ErrorTotal))
	}
	return s.importEntries(ctx, userID, name, mode, req.VaultScope, req.Vault, parsed.Entries, authz)
}

// importEntries is the core of an import, over rows that are already parsed: the .env import
// feeds it the parsed text, and the move-to-vault route feeds it the stored rows themselves, so
// no value is ever re-rendered as .env text and nothing needs escaping.
func (s *Service) importEntries(ctx context.Context, userID, name, mode, vaultScope string, vaultRows []EnvImportVaultRow, entries []EnvEntry, authz EnvImportAuth) (*EnvImportResult, error) {
	st, err := s.ByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, ErrEnvImportStackNotFound
	}
	stored, err := s.loadEnvVars(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	envID := ""
	if st.EnvironmentID != nil {
		envID = *st.EnvironmentID
	}

	vaultKeys := make(map[string]bool, len(vaultRows))
	for _, v := range vaultRows {
		vaultKeys[v.Key] = true
	}
	values, rowDiags, err := s.checkRows(ctx, envID, name, entries, stored, vaultKeys, authz)
	if err != nil {
		return nil, err
	}
	if len(rowDiags) > 0 {
		refused := ErrEnvImportInvalid
		for _, d := range rowDiags {
			if d.Code == envDiagSecretDenied || d.Code == envDiagSecretUnknown {
				refused = ErrEnvImportSecretRef
			}
		}
		return nil, fmt.Errorf("%w: %s", refused, EnvImportInvalidLines(rowDiags, len(rowDiags)))
	}

	scope := vaultScope
	if scope == "" {
		scope = EnvVaultScopeStack
	}
	if scope != EnvVaultScopeStack && scope != EnvVaultScopeEnvironment {
		return nil, fmt.Errorf("%w: unknown scope", ErrEnvImportVaultInvalid)
	}
	plan, err := s.planVault(ctx, name, envID, vaultRows, values, authz)
	if err != nil {
		return nil, err
	}

	type createdSecret struct{ id, name string }
	var created []createdSecret
	var orphans []string
	// rollback removes what this import created and remembers any secret it could not remove.
	rollback := func() {
		for _, c := range created {
			if derr := s.vault.Delete(context.WithoutCancel(ctx), c.id, true); derr != nil {
				slog.Error("rolling back an imported vault secret failed", "secret_id", c.id, "stack", name, "error", derr)
				orphans = append(orphans, c.name)
			}
		}
	}
	// failed rolls back and names any orphaned secret so the operator can remove it by hand.
	failed := func(err error) error {
		rollback()
		if len(orphans) > 0 {
			return fmt.Errorf("%w (vault secrets left behind, remove them by hand: %s)", err, strings.Join(orphans, ", "))
		}
		return err
	}
	result := &EnvImportResult{Mode: mode, Vaulted: []string{}, Linked: []string{}}
	for _, p := range plan {
		if p.linked != nil {
			values[p.row.Key] = "${secret:" + p.row.Name + "}"
			result.Linked = append(result.Linked, p.row.Name)
			continue
		}
		cr := secrets.CreateRequest{Name: p.row.Name, Kind: secrets.KindEnv, Scope: scope, Value: p.value, EnvironmentID: &envID}
		if scope == EnvVaultScopeStack {
			cr.StackName = &name
		}
		sec, _, cerr := s.vault.Create(ctx, userID, envID, cr)
		if cerr != nil {
			if errors.Is(cerr, secrets.ErrDuplicate) {
				return nil, failed(fmt.Errorf("%w: %s", ErrEnvImportVaultExists, p.row.Name))
			}
			return nil, failed(fmt.Errorf("creating vault secret %s: %w", p.row.Name, cerr))
		}
		created = append(created, createdSecret{id: sec.ID, name: p.row.Name})
		values[p.row.Key] = "${secret:" + p.row.Name + "}"
		result.Vaulted = append(result.Vaulted, p.row.Name)
	}
	if len(plan) > 0 {
		result.VaultScope = scope
	}

	final := make(map[string]string, len(stored)+len(values))
	if mode == EnvImportModeMerge {
		for k, v := range stored {
			final[k] = v
		}
	}
	for _, e := range entries {
		switch envStatus(stored, e.Key, values[e.Key]) {
		case EnvStatusNew:
			result.Added++
		case EnvStatusChanged:
			result.Changed++
		default:
			result.Unchanged++
		}
		final[e.Key] = values[e.Key]
	}
	if mode == EnvImportModeReplace {
		for k := range stored {
			if _, ok := values[k]; !ok {
				result.Removed++
			}
		}
	}

	if err := s.writeEnvFile(st.ProjectPath, final); err != nil {
		return nil, failed(fmt.Errorf("writing env file: %w", err))
	}
	if err := s.saveEnvVars(ctx, st.ID, final); err != nil {
		if rerr := s.writeEnvFile(st.ProjectPath, stored); rerr != nil {
			slog.Error("restoring the .env file after a failed import failed", "stack", name, "error", rerr)
		}
		return nil, failed(fmt.Errorf("saving env vars: %w", err))
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, "UPDATE stacks SET updated_at = ? WHERE id = ?", now, st.ID); err != nil {
		slog.Error("touching the stack after an env import failed", "stack", name, "error", err)
	}
	sort.Strings(result.Vaulted)
	sort.Strings(result.Linked)
	return result, nil
}

// planVault validates every vault row before anything is written.
func (s *Service) planVault(ctx context.Context, stack, envID string, rows []EnvImportVaultRow, values map[string]string, authz EnvImportAuth) ([]plannedVault, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	if !authz.Vault || s.vault == nil {
		return nil, ErrEnvImportVaultDenied
	}
	seenKey := map[string]struct{}{}
	seenName := map[string]struct{}{}
	plan := make([]plannedVault, 0, len(rows))
	for _, row := range rows {
		value, ok := values[row.Key]
		if !ok {
			return nil, fmt.Errorf("%w: key %s is not in the text", ErrEnvImportVaultInvalid, row.Key)
		}
		if _, dup := seenKey[row.Key]; dup {
			return nil, fmt.Errorf("%w: key %s listed twice", ErrEnvImportVaultInvalid, row.Key)
		}
		seenKey[row.Key] = struct{}{}
		if err := secrets.ValidateName(row.Name); err != nil {
			return nil, fmt.Errorf("%w: name %q", ErrEnvImportVaultInvalid, row.Name)
		}
		if _, dup := seenName[row.Name]; dup {
			return nil, fmt.Errorf("%w: name %s used twice", ErrEnvImportVaultInvalid, row.Name)
		}
		seenName[row.Name] = struct{}{}

		existing, err := s.vaultSecret(ctx, envID, stack, row.Name)
		if err != nil {
			return nil, err
		}
		switch {
		case existing != nil && !row.Link:
			return nil, fmt.Errorf("%w: %s", ErrEnvImportVaultExists, row.Name)
		case existing != nil:
			if existing.System {
				return nil, fmt.Errorf("%w: %s is host-managed", ErrEnvImportVaultInvalid, row.Name)
			}
			if authz.Use == nil {
				return nil, ErrEnvImportVaultDenied
			}
			// Before the value comparison below: a secret the caller may not use must not answer
			// whether a guess matches it.
			allowed, uerr := s.mayUseSecret(ctx, authz, existing)
			if uerr != nil {
				return nil, uerr
			}
			if !allowed {
				return nil, ErrEnvImportVaultDenied
			}
			// Linking replaces the stack's value with the secret's. When they differ that is a value
			// change the operator did not ask for, so it is refused unless they accepted it.
			if !row.AcceptDifferent && value != "" && !secrets.ContainsReference(value) {
				same, cerr := s.vault.ValueEquals(ctx, existing.ID, value)
				if cerr != nil {
					return nil, fmt.Errorf("comparing with vault secret %s: %w", row.Name, cerr)
				}
				if !same {
					return nil, fmt.Errorf("%w: %s differs from vault secret %s", ErrEnvImportVaultDiffers, row.Key, row.Name)
				}
			}
			plan = append(plan, plannedVault{row: row, linked: existing})
		default:
			if row.Link {
				return nil, fmt.Errorf("%w: no secret %s to link", ErrEnvImportVaultInvalid, row.Name)
			}
			if value == "" || secrets.ContainsReference(value) {
				return nil, fmt.Errorf("%w: %s has nothing to vault", ErrEnvImportVaultInvalid, row.Key)
			}
			plan = append(plan, plannedVault{row: row, value: value})
		}
	}
	return plan, nil
}
