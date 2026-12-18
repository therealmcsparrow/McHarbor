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
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// ErrReferenceText means a credential field was saved as a `${secret:NAME}`
// reference. The text is never stored as a value, because a later boot or sync
// would otherwise treat it as a link nobody with secrets.use made.
var ErrReferenceText = errors.New("a secret reference cannot be saved as a credential value; link the secret instead")

const (
	metaTable          = "secrets_meta"
	metaCutoffKey      = "reference_conversion_cutoff"
	metaColumnsDoneKey = "reference_conversion_columns_done"
)

// IsReferenceText reports whether v is, after trimming, exactly one
// `${secret:NAME}` with a valid name and nothing else. Modules refuse such a
// value on every linkable credential field.
func IsReferenceText(v string) bool {
	_, ok := exactReference(v)
	return ok
}

// CheckNotReference returns ErrReferenceText naming field when value is
// reference text, and nil otherwise.
func CheckNotReference(field, value string) error {
	if IsReferenceText(value) {
		return fmt.Errorf("%w: field %s", ErrReferenceText, field)
	}
	return nil
}

// exactReference returns NAME when value is, after trimming, exactly one
// `${secret:NAME}` and nothing else; text around it is never a link.
func exactReference(value string) (string, bool) {
	v := strings.TrimSpace(value)
	names, _ := parseReferences(v)
	if len(names) != 1 || v != referencePrefix+names[0]+"}" {
		return "", false
	}
	return names[0], true
}

// ReferenceCutoff is the moment the one-time conversion first ran. Only a row
// last saved at or before it can hold reference text a user typed before saves
// started refusing it; anything saved later is never converted at boot.
type ReferenceCutoff struct{ at time.Time }

var stampLayouts = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"}

// Covers reports whether a row last updated at updatedAt predates the cutoff. A
// missing or unreadable stamp counts as predating it: such a row was written by
// an older save path that kept none.
func (c ReferenceCutoff) Covers(updatedAt string) bool {
	v := strings.TrimSpace(updatedAt)
	if v == "" {
		return true
	}
	for _, layout := range stampLayouts {
		if t, err := time.Parse(layout, v); err == nil {
			return !t.After(c.at)
		}
	}
	return true
}

// ReferenceCutoff returns the conversion cutoff, recording it as now on the
// first call, before anything is converted, so every pass shares one moment.
func (s *Service) ReferenceCutoff(ctx context.Context) (ReferenceCutoff, error) {
	now := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	if err := s.setMetaOnce(ctx, metaCutoffKey, now); err != nil {
		return ReferenceCutoff{}, err
	}
	raw, ok, err := s.metaValue(ctx, metaCutoffKey)
	if err != nil {
		return ReferenceCutoff{}, err
	}
	if !ok {
		return ReferenceCutoff{}, fmt.Errorf("reading %s: not recorded", metaCutoffKey)
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ReferenceCutoff{}, fmt.Errorf("reading %s: %w", metaCutoffKey, err)
	}
	return ReferenceCutoff{at: at}, nil
}

func (s *Service) metaValue(ctx context.Context, key string) (string, bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM "+metaTable+" WHERE id = ?", key).Scan(&value) // SQL identifier: metaTable is a constant
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading %s: %w", key, err)
	}
	return value, true, nil
}

// setMetaOnce records key only when it has no value yet.
func (s *Service) setMetaOnce(ctx context.Context, key, value string) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO "+metaTable+ // SQL identifier: metaTable is a constant
		" (id, value, created_at, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT (id) DO NOTHING",
		key, value, value, value); err != nil {
		return fmt.Errorf("recording %s: %w", key, err)
	}
	return nil
}

// BootAdopt is the start-up credential pass: it converts stored `${secret:NAME}`
// text into links first, then adopts what is left. The order matters, because
// adoption would otherwise copy the reference text into a system secret as if it
// were the credential.
func (s *Service) BootAdopt(ctx context.Context) error {
	if s == nil || s.db == nil || s.enc == nil {
		return nil
	}
	converted, err := s.ConvertReferenceText(ctx)
	if err != nil {
		slog.Error("converting stored secret references into vault links failed", "error", err)
	}
	if converted > 0 {
		slog.Info("stored secret references converted into vault links", "fields", converted)
	}
	return s.AdoptAll(ctx)
}

// pendingConversion is one credential field whose stored value may be a
// `${secret:NAME}` reference.
type pendingConversion struct {
	id, label, legacy, pointer, updatedAt string
}

// ConvertReferenceText links Linkable columns whose own value is exactly
// `${secret:NAME}`, whether it still sits in the legacy column or was already
// adopted as a system secret. It is a one-time migration of text saved before
// saves refused it: only rows last saved at or before the recorded cutoff are
// considered, and once a pass has finished without a failed row it is recorded
// and later boots skip the columns altogether. A field converts only when
// exactly one non-system secret of that name passes the row's scope rule;
// anything else is left and logged by table, row and field, never by value.
// No permission is checked: there is no user at boot. A row that fails is
// logged and the pass moves on.
func (s *Service) ConvertReferenceText(ctx context.Context) (int, error) {
	if s == nil || s.db == nil || s.enc == nil {
		return 0, nil
	}
	cutoff, err := s.ReferenceCutoff(ctx)
	if err != nil {
		return 0, err
	}
	if _, done, err := s.metaValue(ctx, metaColumnsDoneKey); err != nil || done {
		return 0, err
	}
	converted, failed := 0, 0
	for _, spec := range linkCatalog() {
		if !spec.Linkable {
			continue
		}
		n, bad, err := s.convertColumn(ctx, spec, cutoff)
		converted += n
		failed += bad
		if err != nil {
			return converted, fmt.Errorf("converting %s.%s: %w", spec.Table, spec.ValueColumn, err)
		}
	}
	if failed == 0 {
		if err := s.setMetaOnce(ctx, metaColumnsDoneKey, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return converted, err
		}
	}
	return converted, nil
}

func (s *Service) convertColumn(ctx context.Context, spec LegacyColumn, cutoff ReferenceCutoff) (converted, failed int, err error) {
	label := "''"
	if spec.LabelColumn != "" {
		label = spec.LabelColumn
	}
	// No LIMIT: a boot sweep must see every row of the column.
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf( // SQL identifier: table and column names come from the compiled-in catalogue
		"SELECT %s, %s, %s, %s, COALESCE(CAST(updated_at AS TEXT), '') FROM %s WHERE (%s IS NOT NULL AND %s != '') OR (%s IS NOT NULL AND %s != '')",
		spec.IDColumn, label, spec.ValueColumn, spec.SecretIDColumn, spec.Table,
		spec.ValueColumn, spec.ValueColumn, spec.SecretIDColumn, spec.SecretIDColumn,
	))
	if err != nil {
		return 0, 0, fmt.Errorf("selecting rows: %w", err)
	}
	var pending []pendingConversion
	for rows.Next() {
		var p pendingConversion
		var lbl, legacy, pointer sql.NullString
		if err := rows.Scan(&p.id, &lbl, &legacy, &pointer, &p.updatedAt); err != nil {
			coredb.CloseRows(rows)
			return 0, 0, fmt.Errorf("scanning row: %w", err)
		}
		p.label, p.legacy, p.pointer = lbl.String, legacy.String, pointer.String
		pending = append(pending, p)
	}
	err = rows.Err()
	coredb.CloseRows(rows)
	if err != nil {
		return 0, 0, fmt.Errorf("iterating rows: %w", err)
	}

	// bounded by the rows read above for one catalogue entry
	for _, p := range pending {
		if !cutoff.Covers(p.updatedAt) {
			continue
		}
		name, ok := s.storedReference(ctx, p)
		if !ok {
			continue
		}
		t := LinkTarget{Table: spec.Table, RowID: p.id, Field: spec.ValueColumn, RowName: p.label}
		if spec.EnvScoped {
			t.EnvironmentID = p.id
		}
		sec, err := s.uniqueUserSecret(ctx, name, t, rowEnvironment(spec, t))
		if err == nil && sec == nil {
			slog.Warn("a stored secret reference was left as is: it names no single linkable secret",
				"table", spec.Table, "row", p.id, "field", spec.ValueColumn)
			continue
		}
		if err == nil {
			err = s.writeLink(ctx, spec, t, sec)
		}
		if err != nil {
			failed++
			slog.Warn("a stored secret reference could not be converted; the row is left as is",
				"table", spec.Table, "row", p.id, "field", spec.ValueColumn, "error", err)
			continue
		}
		converted++
	}
	return converted, failed, nil
}

// storedReference reports the secret name when the field's effective own value
// is exactly a reference. A pointer to a user secret is already a link; a
// pointer to a system secret means the vault copy is what the module reads, so
// that copy is the one inspected.
func (s *Service) storedReference(ctx context.Context, p pendingConversion) (string, bool) {
	if p.pointer == "" {
		if p.legacy == "" {
			return "", false
		}
		value, err := s.decryptLegacy(p.legacy, p.id) //nolint:contextcheck // encryption.Decrypt takes no context; its ring reload bounds its own timeout
		if err != nil {
			return "", false
		}
		return exactReference(value)
	}
	var ciphertext string
	var system int
	err := s.db.QueryRowContext(ctx, "SELECT value, system FROM secrets WHERE id = ?", p.pointer).Scan(&ciphertext, &system)
	if err != nil || system != 1 {
		return "", false
	}
	value, err := s.decryptValue(ciphertext, p.pointer)
	if err != nil {
		return "", false
	}
	return exactReference(value)
}

// uniqueUserSecret finds the one non-system secret called name that the row t
// (in rowEnv, "" for a row with no environment) may link, using the same scope
// rule as Link. It returns nil for none or more than one.
func (s *Service) uniqueUserSecret(ctx context.Context, name string, t LinkTarget, rowEnv string) (*Secret, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, version, scope, environment_id FROM secrets WHERE name = ? AND system = 0 LIMIT 1000", name)
	if err != nil {
		return nil, fmt.Errorf("looking up secret %s: %w", name, err)
	}
	var found []*Secret
	for rows.Next() {
		sec := &Secret{}
		var env sql.NullString
		if err := rows.Scan(&sec.ID, &sec.Version, &sec.Scope, &env); err != nil {
			coredb.CloseRows(rows)
			return nil, fmt.Errorf("scanning secret %s: %w", name, err)
		}
		if env.Valid {
			sec.EnvironmentID = &env.String
		}
		if _, err := checkLinkScope(sec, t, rowEnv); err == nil {
			found = append(found, sec)
		}
	}
	err = rows.Err()
	coredb.CloseRows(rows)
	if err != nil {
		return nil, fmt.Errorf("iterating secret %s: %w", name, err)
	}
	if len(found) != 1 {
		return nil, nil
	}
	return found[0], nil
}

// ConvertConfigReferenceText converts `${secret:NAME}` in the secret fields of
// one plaintext config map into links, for the modules whose plugin config is a
// JSON map. cfg is the decrypted stored config and is not modified; the result
// is the config to store, with the links under ConfigLinksKey and the converted
// fields' values gone. Only exact references to exactly one global non-system
// secret convert, and no permission is checked (boot, no user), so the caller
// must only pass a row saved at or before ReferenceCutoff. Anything else stays
// and is logged by table, row and field. The caller stores the map and then
// calls SyncConfigLinkReferences on the same transaction.
func (s *Service) ConvertConfigReferenceText(
	ctx context.Context, owner LinkTarget, secretKeys []string, cfg map[string]string,
) (map[string]string, bool, error) {
	if !configLinkOwners[owner.Table] {
		return nil, false, fmt.Errorf("%w: %s does not hold config links", ErrNotLinkable, owner.Table)
	}
	links, err := ConfigLinksOf(cfg)
	if err != nil {
		return nil, false, err
	}
	out := make(map[string]string, len(cfg))
	for k, v := range cfg {
		out[k] = v
	}
	changed := false
	for _, field := range secretKeys {
		if _, linked := links[field]; linked {
			continue
		}
		value, ok := out[field]
		if !ok || !strings.Contains(value, referencePrefix) {
			continue
		}
		id, err := s.configSecretByName(ctx, field, strings.TrimSpace(value))
		if errors.Is(err, ErrConfigLinkUnresolved) {
			slog.Warn("a stored secret reference was left as is: it names no single linkable secret",
				"table", owner.Table, "row", owner.RowID, "field", field)
			continue
		}
		if err != nil {
			return nil, false, err
		}
		links[field] = id
		delete(out, field)
		changed = true
	}
	if !changed {
		return cfg, false, nil
	}
	if err := setConfigLinks(out, links); err != nil {
		return nil, false, err
	}
	return out, true, nil
}
