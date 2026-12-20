// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Errors a link or a linked read returns. Handlers map them onto i18n codes
// with errors.Is; each is wrapped with the secret and the store it concerns.
var (
	// ErrLinkedSecretMissing means a field links a user secret that no longer
	// exists and holds no own value; the read fails rather than going empty.
	ErrLinkedSecretMissing = errors.New("linked secret is missing")
	// ErrLinkScopeDenied means the secret's scope may not be linked into this
	// row, or the caller lacks secrets.use at the secret's scope.
	ErrLinkScopeDenied = errors.New("secret may not be linked here")
	// ErrLinkSystemSecret means the chosen secret is a host-managed copy of an
	// own value; only an operator's own secrets can be linked.
	ErrLinkSystemSecret = errors.New("a system secret cannot be linked")
	// ErrNotLinkable means the column is not a Linkable LegacyCatalog entry.
	ErrNotLinkable = errors.New("field is not linkable")
	// ErrLinkedInUse means a credential field still links the secret; Delete
	// returns it whatever force says, because removing it would empty the field.
	ErrLinkedInUse = errors.New("secret is linked by a credential field")
	// ErrLinkedScopeChange means a scope change was refused because a credential
	// field links the secret: config links would stop reading it while column
	// links kept doing so, so the two kinds of link would disagree.
	ErrLinkedScopeChange = errors.New("a linked secret cannot change scope")
)

// linkResourcePrefix starts a link reference's resource_type, so the delete
// block and the prune sweep can tell a link row from a resolver row.
const linkResourcePrefix = "link:"

// LinkTarget names one credential field on one module row. Field is the
// catalogue's ValueColumn; the pointer column always comes from the catalogue.
type LinkTarget struct {
	Table, RowID, Field string
	RowName             string
	// EnvironmentID is the row's environment, "" for rows that have none.
	EnvironmentID string
}

// LinkInfo is what a form shows for a linked field: which secret, never its
// value, so an API response cannot carry the credential.
type LinkInfo struct {
	SecretID, Name string
	Version        int
	Scope          string
}

// linkCatalog is the catalogue Link, Unlink and LinkOf resolve targets against.
// It is LegacyCatalog in production; tests swap it to exercise the environment
// scope rule while the environments entries are not yet Linkable.
var linkCatalog = LegacyCatalog

// linkableSpec finds the catalogue entry for a target, refusing every column
// the catalogue does not mark Linkable.
func linkableSpec(t LinkTarget) (LegacyColumn, error) {
	for _, spec := range linkCatalog() {
		if spec.Table == t.Table && spec.ValueColumn == t.Field && spec.Linkable {
			return spec, nil
		}
	}
	return LegacyColumn{}, fmt.Errorf("%w: %s.%s", ErrNotLinkable, t.Table, t.Field)
}

// rowEnvironment is the environment a row may link from. Only the environments
// table's own columns have one; every other store links global secrets only.
func rowEnvironment(spec LegacyColumn, t LinkTarget) string {
	if spec.EnvScoped {
		return t.RowID
	}
	return ""
}

func linkReference(t LinkTarget, secretID string, version int) SecretReference {
	field := t.Field
	name := t.RowName
	if name == "" {
		name = t.RowID
	}
	ref := SecretReference{
		SecretID:       secretID,
		ResourceType:   linkResourcePrefix + t.Table,
		ResourceID:     t.RowID,
		ResourceName:   &name,
		Field:          &field,
		AppliedVersion: version,
	}
	if t.EnvironmentID != "" {
		env := t.EnvironmentID
		ref.EnvironmentID = &env
	}
	return ref
}

// Link points a credential field at a user secret. It refuses a system secret,
// a secret outside the row's scope and a caller without secrets.use at the
// secret's scope before anything is written, then sets the pointer, clears the
// own value and records the one reference row in a single transaction.
func (s *Service) Link(ctx context.Context, userID string, t LinkTarget, secretID string) error {
	if t.RowID == "" {
		return ErrNotFound
	}
	spec, sec, err := s.checkLink(ctx, userID, t, secretID)
	if err != nil {
		return err
	}
	return s.writeLink(ctx, spec, t, sec)
}

// CheckLink runs every refusal Link would, without writing, so a request that
// links several fields can be refused as a whole before any of them is written.
// RowID may be empty for a row not inserted yet, except on environment-scoped
// columns, whose scope rule needs it.
func (s *Service) CheckLink(ctx context.Context, userID string, t LinkTarget, secretID string) error {
	_, _, err := s.checkLink(ctx, userID, t, secretID)
	return err
}

func (s *Service) checkLink(ctx context.Context, userID string, t LinkTarget, secretID string) (LegacyColumn, *Secret, error) {
	spec, err := linkableSpec(t)
	if err != nil {
		return LegacyColumn{}, nil, err
	}
	if t.RowID == "" && spec.EnvScoped {
		return LegacyColumn{}, nil, ErrNotFound
	}
	sec, err := s.checkLinkSecret(ctx, userID, t, secretID, rowEnvironment(spec, t))
	if err != nil {
		return LegacyColumn{}, nil, err
	}
	return spec, sec, nil
}

// checkLinkSecret is the half of a link check that is about the secret: it
// exists, is not a system secret, its scope fits rowEnv ("" for a row with no
// environment) and the caller holds secrets.use at that scope. Column links
// and config-map links both call it, so the two cannot drift apart.
func (s *Service) checkLinkSecret(ctx context.Context, userID string, t LinkTarget, secretID, rowEnv string) (*Secret, error) {
	sec, err := s.ByID(ctx, secretID)
	if errors.Is(err, ErrNotFound) {
		// A missing secret answers the same as a refused one until the caller
		// holds the global grant, so ids cannot be probed without secrets.use.
		if useErr := s.requireSecretsUse(ctx, userID, ""); useErr != nil {
			return nil, useErr
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if sec.System {
		return nil, fmt.Errorf("%w: secret %s for %s.%s", ErrLinkSystemSecret, secretID, t.Table, t.Field)
	}

	if _, err := checkLinkScope(sec, t, rowEnv); err != nil {
		return nil, err
	}
	// secrets.use at the secret's scope (checkLinkScope's environment is the secret's own), then
	// the folder grants: one Authorize, answered as the same scope refusal either way.
	if err := s.Authorize(ctx, AccessRequest{UserID: userID, Secret: sec, Action: ActionUse}); err != nil {
		if errors.Is(err, ErrAccessDenied) && !errors.Is(err, ErrLinkScopeDenied) {
			return nil, fmt.Errorf("%w: %w", ErrLinkScopeDenied, err)
		}
		return nil, err
	}
	return sec, nil
}

// checkLinkScope is the scope rule both a user's link and the boot conversion
// apply: a global secret always fits, an environment secret only the row of its
// own environment (rowEnv, "" for a row with none). It returns the environment
// the caller's secrets.use grant is needed at, "" meaning the global grant.
func checkLinkScope(sec *Secret, t LinkTarget, rowEnv string) (string, error) {
	if sec.Scope == ScopeGlobal {
		return "", nil
	}
	sameEnv := rowEnv != "" && sec.EnvironmentID != nil && *sec.EnvironmentID == rowEnv
	if !sameEnv || sec.Scope != ScopeEnvironment {
		return "", fmt.Errorf("%w: %s secret %s cannot be linked into %s.%s of %q",
			ErrLinkScopeDenied, sec.Scope, sec.ID, t.Table, t.Field, t.RowID)
	}
	return rowEnv, nil
}

// permSecretsUse is the key the secrets module registers; core/secrets cannot import
// that module, so it names the key itself rather than reading it from core/rbac.
const permSecretsUse rbac.Permission = "secrets.use"

// requireSecretsUse asks for secrets.use at the secret's scope: "" is the
// global grant, which an assignment on one environment never supplies.
func (s *Service) requireSecretsUse(ctx context.Context, userID, envID string) error {
	if s.auth == nil {
		return fmt.Errorf("%w: no authorizer", ErrLinkScopeDenied)
	}
	allowed, err := s.auth.HasPermission(ctx, userID, envID, permSecretsUse)
	if err != nil {
		return fmt.Errorf("checking secrets.use: %w", err)
	}
	if !allowed {
		return fmt.Errorf("%w: secrets.use required at environment %q", ErrLinkScopeDenied, envID)
	}
	return nil
}

func (s *Service) writeLink(ctx context.Context, spec LegacyColumn, t LinkTarget, sec *Secret) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning link transaction: %w", err)
	}
	defer coredb.RollbackTx(tx)

	// The secret is read again inside the transaction: it may have been deleted,
	// adopted as a system copy or re-scoped since the checks ran.
	var scope string
	var system int
	var envID sql.NullString
	err = tx.QueryRowContext(ctx,
		"SELECT scope, system, environment_id FROM secrets WHERE id = ?", sec.ID,
	).Scan(&scope, &system, &envID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("re-reading linked secret: %w", err)
	}
	if system == 1 {
		return fmt.Errorf("%w: secret %s for %s.%s", ErrLinkSystemSecret, sec.ID, t.Table, t.Field)
	}
	if scope != sec.Scope || envID.String != stringOrEmpty(sec.EnvironmentID) {
		return fmt.Errorf("%w: secret %s changed scope while it was being linked", ErrLinkScopeDenied, sec.ID)
	}

	var previous sql.NullString
	err = tx.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
		"SELECT %s FROM %s WHERE %s = ?", spec.SecretIDColumn, spec.Table, spec.IDColumn,
	), t.RowID).Scan(&previous)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("reading current link: %w", err)
	}
	if previous.String != "" && previous.String != sec.ID {
		if err := deleteReference(ctx, tx, previous.String, linkResourcePrefix+t.Table, t.RowID, t.Field); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
		"UPDATE %s SET %s = ?, %s = '' WHERE %s = ?",
		spec.Table, spec.SecretIDColumn, spec.ValueColumn, spec.IDColumn,
	), sec.ID, t.RowID); err != nil {
		return fmt.Errorf("writing link: %w", err)
	}
	if err := touchReference(ctx, tx, linkReference(t, sec.ID, sec.Version)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing link: %w", err)
	}
	return nil
}

// Unlink clears a linked field's pointer and its one reference row. A field
// holding an own value (no pointer, or a system secret) is left untouched.
func (s *Service) Unlink(ctx context.Context, t LinkTarget) error {
	spec, err := linkableSpec(t)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning unlink transaction: %w", err)
	}
	defer coredb.RollbackTx(tx)

	var pointer sql.NullString
	var system sql.NullInt64
	err = tx.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
		"SELECT t.%s, s.system FROM %s t LEFT JOIN secrets s ON s.id = t.%s WHERE t.%s = ?",
		spec.SecretIDColumn, spec.Table, spec.SecretIDColumn, spec.IDColumn,
	), t.RowID).Scan(&pointer, &system)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("reading current link: %w", err)
	}
	// A vanished secret (system NULL) is a broken link and is cleared too; the
	// legacy column, empty or not, is what the field reads from afterwards.
	if pointer.String == "" || (system.Valid && system.Int64 == 1) {
		return nil
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
		"UPDATE %s SET %s = NULL WHERE %s = ?", spec.Table, spec.SecretIDColumn, spec.IDColumn,
	), t.RowID); err != nil {
		return fmt.Errorf("clearing link: %w", err)
	}
	if err := deleteReference(ctx, tx, pointer.String, linkResourcePrefix+t.Table, t.RowID, t.Field); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing unlink: %w", err)
	}
	return nil
}

// LinkOf reports which user secret a field links, or nil when it holds an own
// value. A link whose secret is gone with no own value beside it is
// ErrLinkedSecretMissing, so a form can show the broken link.
func (s *Service) LinkOf(ctx context.Context, t LinkTarget) (*LinkInfo, error) {
	spec, err := linkableSpec(t)
	if err != nil {
		return nil, err
	}
	var pointer, legacy sql.NullString
	err = s.db.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
		"SELECT %s, %s FROM %s WHERE %s = ?", spec.SecretIDColumn, spec.ValueColumn, spec.Table, spec.IDColumn,
	), t.RowID).Scan(&pointer, &legacy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading link: %w", err)
	}
	if pointer.String == "" {
		return nil, nil
	}

	var info LinkInfo
	var system int
	err = s.db.QueryRowContext(ctx,
		"SELECT id, name, version, scope, system FROM secrets WHERE id = ?", pointer.String,
	).Scan(&info.SecretID, &info.Name, &info.Version, &info.Scope, &system)
	if errors.Is(err, sql.ErrNoRows) {
		if legacy.String != "" {
			return nil, nil
		}
		return nil, missingLinked(t, pointer.String)
	}
	if err != nil {
		return nil, fmt.Errorf("reading linked secret: %w", err)
	}
	if system == 1 {
		return nil, nil
	}
	return &info, nil
}

// LinkView is the JSON shape a module response carries for a linked field: the
// secret's id, name, version and scope, never its value. Missing marks a link
// whose secret has been deleted.
type LinkView struct {
	SecretID string `json:"secretId"`
	Name     string `json:"name,omitempty"`
	Version  int    `json:"version,omitempty"`
	Scope    string `json:"scope,omitempty"`
	Missing  bool   `json:"missing,omitempty"`
}

// LinkViewOf is LinkOf shaped for a response: nil for an own value, a Missing
// view naming the secret for a broken link, so one dead link never fails a
// whole list or detail response. Any other error is returned.
func (s *Service) LinkViewOf(ctx context.Context, t LinkTarget) (*LinkView, error) {
	info, err := s.LinkOf(ctx, t)
	if errors.Is(err, ErrLinkedSecretMissing) {
		spec, specErr := linkableSpec(t)
		if specErr != nil {
			return nil, specErr
		}
		var pointer sql.NullString
		if err := s.db.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
			"SELECT %s FROM %s WHERE %s = ?", spec.SecretIDColumn, spec.Table, spec.IDColumn,
		), t.RowID).Scan(&pointer); err != nil {
			return nil, fmt.Errorf("reading broken link: %w", err)
		}
		return &LinkView{SecretID: pointer.String, Missing: true}, nil
	}
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, nil
	}
	return &LinkView{SecretID: info.SecretID, Name: info.Name, Version: info.Version, Scope: info.Scope}, nil
}

// ReadCredential replaces ReadThrough for linkable columns. A system pointer
// keeps today's fallback to the legacy column; a user pointer reads the
// secret's current value with no fallback, and a vanished one fails loud.
func (s *Service) ReadCredential(
	ctx context.Context, t LinkTarget, pointer sql.NullString, legacyCiphertext string,
) (string, error) {
	if pointer.String == "" {
		return s.readLegacy(legacyCiphertext)
	}

	var ciphertext string
	var version, system int
	err := s.db.QueryRowContext(ctx,
		"SELECT value, version, system FROM secrets WHERE id = ?", pointer.String,
	).Scan(&ciphertext, &version, &system)
	if errors.Is(err, sql.ErrNoRows) {
		if legacyCiphertext == "" {
			return "", missingLinked(t, pointer.String)
		}
		slog.Warn("an own-value credential's vault copy is gone; reading the legacy column",
			"secret_id", pointer.String, "table", t.Table, "field", t.Field)
		return s.readLegacy(legacyCiphertext)
	}
	if err != nil {
		return "", fmt.Errorf("reading credential %s.%s: %w", t.Table, t.Field, err)
	}

	if system == 0 {
		// An expired secret whose policy blocks on expiry serves no new credential read.
		if err := s.expiryBlocked(ctx, pointer.String, ""); err != nil {
			return "", err
		}
	}
	value, err := s.decryptValue(ciphertext, pointer.String)
	if system == 1 {
		if err == nil {
			return value, nil
		}
		slog.Warn("reading an adopted credential from the vault failed; falling back to the legacy column",
			"secret_id", pointer.String, "error", err)
		return s.readLegacy(legacyCiphertext)
	}
	if err != nil {
		return "", fmt.Errorf("reading linked secret %s for %s.%s: %w", pointer.String, t.Table, t.Field, err)
	}
	s.recordUse(ctx, pointer.String, version, ResolveScope{}, "")
	return value, nil
}

func (s *Service) readLegacy(legacyCiphertext string) (string, error) {
	if legacyCiphertext == "" {
		return "", nil
	}
	return s.decryptLegacy(legacyCiphertext, "")
}

func stringOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func missingLinked(t LinkTarget, secretID string) error {
	name := t.RowName
	if name == "" {
		name = t.RowID
	}
	return fmt.Errorf("%w: secret %s linked by %s.%s on %q", ErrLinkedSecretMissing, secretID, t.Table, t.Field, name)
}

// LinkReferences lists the rows of credential fields that link a secret, so a
// refused delete can name them. Resolver references are not included, nor are
// links whose row has since been deleted (an environment delete cascades them).
func (s *Service) LinkReferences(ctx context.Context, secretID string) ([]SecretReference, error) {
	return linkReferences(ctx, s.db, secretID)
}

// querier is what *sql.DB and *sql.Tx both offer, so the link sweeps run on
// either: a delete runs them inside its own transaction.
type querier interface {
	execer
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func linkReferences(ctx context.Context, q querier, secretID string) ([]SecretReference, error) {
	refs, err := referencesOf(ctx, q, secretID)
	if err != nil {
		return nil, err
	}
	tables := linkTables()
	out := make([]SecretReference, 0, len(refs))
	for _, ref := range refs {
		if !strings.HasPrefix(ref.ResourceType, linkResourcePrefix) {
			continue
		}
		exists, err := linkTargetExists(ctx, q, tables, ref.ResourceType, ref.ResourceID)
		if err != nil {
			return nil, err
		}
		if exists {
			out = append(out, ref)
		}
	}
	if err := withLiveLinkNames(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

// identityProviderLabel addresses identity_providers, a config-link owner the
// LegacyCatalog does not list because it has no credential column.
var identityProviderLabel = LegacyColumn{Table: "identity_providers", IDColumn: "id", LabelColumn: "name"}

// withLiveLinkNames replaces the resource name a link reference recorded at link
// time with the row's current name, so a renamed registry, repository, location,
// provider or channel shows under its new name. A row that is gone or a table
// without a name column keeps the recorded one.
func withLiveLinkNames(ctx context.Context, q querier, refs []SecretReference) error {
	tables := linkTables()
	tables[identityProviderLabel.Table] = identityProviderLabel
	for i := range refs {
		if !strings.HasPrefix(refs[i].ResourceType, linkResourcePrefix) {
			continue
		}
		spec, known := tables[strings.TrimPrefix(refs[i].ResourceType, linkResourcePrefix)]
		if !known || spec.LabelColumn == "" {
			continue
		}
		var name sql.NullString
		err := q.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
			"SELECT %s FROM %s WHERE %s = ?", spec.LabelColumn, spec.Table, spec.IDColumn,
		), refs[i].ResourceID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading the name of link target %s %s: %w", spec.Table, refs[i].ResourceID, err)
		}
		if name.Valid && name.String != "" {
			live := name.String
			refs[i].ResourceName = &live
		}
	}
	return nil
}

// PruneOrphanedLinkReferences deletes link references whose row is gone, such as
// the git_repos an environment delete cascades away, and returns how many it
// removed. A table the catalogue does not know is left untouched.
func (s *Service) PruneOrphanedLinkReferences(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("beginning prune transaction: %w", err)
	}
	defer coredb.RollbackTx(tx)
	removed, err := pruneOrphanedLinks(ctx, tx, "")
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing prune: %w", err)
	}
	return removed, nil
}

// pruneOrphanedLinks removes the orphaned link references of one secret, or of
// every secret when secretID is empty, on q so a caller can make the read and
// the deletes one transaction.
func pruneOrphanedLinks(ctx context.Context, q querier, secretID string) (int, error) {
	query := "SELECT id, resource_type, resource_id FROM secret_references WHERE resource_type LIKE 'link:%'"
	var args []any
	if secretID != "" {
		query += " AND secret_id = ?"
		args = append(args, secretID)
	}
	rows, err := q.QueryContext(ctx, query, args...) // No LIMIT: a sweep must see every link reference
	if err != nil {
		return 0, fmt.Errorf("listing link references: %w", err)
	}
	type linkRow struct{ id, resourceType, resourceID string }
	var all []linkRow
	for rows.Next() {
		var r linkRow
		if err := rows.Scan(&r.id, &r.resourceType, &r.resourceID); err != nil {
			coredb.CloseRows(rows)
			return 0, fmt.Errorf("scanning link reference: %w", err)
		}
		all = append(all, r)
	}
	err = rows.Err()
	coredb.CloseRows(rows)
	if err != nil {
		return 0, fmt.Errorf("iterating link references: %w", err)
	}

	// The rows are read out first so no cursor is open while the targets are probed.
	tables := linkTables()
	var orphaned []string
	for _, r := range all {
		exists, err := linkTargetExists(ctx, q, tables, r.resourceType, r.resourceID)
		if err != nil {
			return 0, err
		}
		if !exists {
			orphaned = append(orphaned, r.id)
		}
	}

	removed := 0
	for _, id := range orphaned {
		result, err := q.ExecContext(ctx, "DELETE FROM secret_references WHERE id = ?", id)
		if err != nil {
			return removed, fmt.Errorf("deleting orphaned link reference: %w", err)
		}
		removed += int(coredb.RowsAffected(result))
	}
	return removed, nil
}

// linkTargetExists reports whether the row a link reference names is still
// there. A table outside the catalogue counts as existing, so an unfamiliar
// reference is never discarded on a guess.
func linkTargetExists(ctx context.Context, q querier, tables map[string]LegacyColumn, resourceType, resourceID string) (bool, error) {
	spec, known := tables[strings.TrimPrefix(resourceType, linkResourcePrefix)]
	if !known {
		return true, nil
	}
	var one int
	err := q.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in LegacyCatalog
		"SELECT 1 FROM %s WHERE %s = ?", spec.Table, spec.IDColumn,
	), resourceID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking link target %s %s: %w", spec.Table, resourceID, err)
	}
	return true, nil
}

// linkTables indexes the catalogue by table once per sweep, so a probe per
// reference does not rebuild the whole catalogue.
func linkTables() map[string]LegacyColumn {
	catalog := linkCatalog()
	out := make(map[string]LegacyColumn, len(catalog))
	for _, spec := range catalog {
		if _, seen := out[spec.Table]; !seen {
			out[spec.Table] = spec
		}
	}
	return out
}

// DeleteReference removes exactly one reference row, addressed by the same
// ref_key TouchReference writes, so unlinking one field leaves every other use.
func (s *Service) DeleteReference(ctx context.Context, secretID, resourceType, resourceID, field string) error {
	return deleteReference(ctx, s.db, secretID, resourceType, resourceID, field)
}

func deleteReference(ctx context.Context, db execer, secretID, resourceType, resourceID, field string) error {
	var fieldPtr *string
	if field != "" {
		fieldPtr = &field
	}
	if _, err := db.ExecContext(ctx,
		"DELETE FROM secret_references WHERE ref_key = ?",
		refKey(secretID, resourceType, resourceID, fieldPtr),
	); err != nil {
		return fmt.Errorf("deleting secret reference: %w", err)
	}
	return nil
}
