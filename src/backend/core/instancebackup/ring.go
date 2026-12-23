// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ringKeysTable holds the wrapped data and HMAC keys (modules/encryptionkeys owns its schema).
const ringKeysTable = "encryption_keys"

// sealTables hold the vault seal. An export without them must not leave the replaced instance's seal
// standing around a master key the restore swaps out.
var sealTables = map[string]bool{"seal_config": true, "seal_envelopes": true}

// ringTables are the key ring and its re-encryption bookkeeping. A full restore brings them
// together with the export's master key; when the export has none (a pre-release backup) the
// target's are cleared, since they are wrapped with a master key the restore replaces.
var ringTables = map[string]bool{
	ringKeysTable: true, "encryption_rekey_runs": true, "encryption_rekey_progress": true, "encryption_switch_jobs": true,
	"encryption_master_changes": true, "encryption_master_nodes": true,
}

// selectiveExcluded are never copied by a selective restore: the ring tables, which only open
// with their own master key; the vault seal, whose rows are the only wraps of the target's own master
// key, so replacing them would lose it; and cluster_state, whose key-check digest is keyed by the ring's
// HMAC key and would stop the target from starting.
var selectiveExcluded = map[string]bool{
	ringKeysTable: true, "encryption_rekey_runs": true, "encryption_rekey_progress": true, "encryption_switch_jobs": true, "cluster_state": true,
	"seal_config": true, "seal_envelopes": true, "encryption_master_changes": true, "encryption_master_nodes": true,
}

// vaultCells names, per vault column, the column holding the secret id its value is bound to.
// A restore keeps row ids, so the id the row carries is the id it has on the target.
var vaultCells = map[string]string{
	"secrets.value":         "id",
	"secret_versions.value": "secret_id",
}

// fingerprint is a token column and the keyed digest beside it that authenticates the token.
// The digest is keyed by the ring's HMAC key, so a selective restore recomputes it with the
// target's key from the token it just re-sealed; a copied digest would match nothing there.
type fingerprint struct{ table, token, hash string }

// fingerprintCols are the agent token (modules/agent) and SCIM bearer (modules/scim) digests;
// TestFingerprintColumnsMatchSchema holds them to the schema.
var fingerprintCols = []fingerprint{
	{table: "environments", token: "agent_token", hash: "agent_token_hash"},
	{table: "scim_endpoints", token: "encrypted_token", hash: "token_hash"},
}

func fingerprintOf(table string) (fingerprint, bool) {
	for _, f := range fingerprintCols {
		if strings.EqualFold(f.table, table) {
			return f, true
		}
	}
	return fingerprint{}, false
}

// vaultAAD is the vault's associated data; it must equal core/secrets VaultAAD, which this
// platform package cannot import sideways (TestVaultAADMatchesSecrets holds them together).
func vaultAAD(secretID string) string { return "secret:" + secretID }

// v1Wrapper is identity provider config's historical extra prefix in front of a v1 value.
const v1Wrapper = "enc:v1:"

// errUndecryptable marks a copied value the restore refuses to write: it does not open with
// the export's keys, or it is in a shape that would not open on the target.
var errUndecryptable = errors.New("a copied value does not open with the export's keys")

// The fixed reasons a value is refused; each wraps errUndecryptable and none carries a value.
var (
	errVaultOutsideVault = fmt.Errorf("%w: a vault (v2a) value outside the vault", errUndecryptable)
	errMissingSecretID   = fmt.Errorf("%w: a vault row has no secret id", errUndecryptable)
	errNestedValue       = fmt.Errorf("%w: a value decrypts to another sealed value", errUndecryptable)
	errMalformedValue    = fmt.Errorf("%w: a sealed value is malformed", errUndecryptable)
)

// undecryptableReason is the fixed text a log line may carry for err; the cause chain is not
// logged, because a decoder error can quote part of its input.
func undecryptableReason(err error) string {
	switch {
	case errors.Is(err, encryption.ErrUnknownKid):
		return "unknown key id"
	case errors.Is(err, encryption.ErrAADRequired):
		return "associated data required"
	}
	for _, known := range []error{errVaultOutsideVault, errMissingSecretID, errNestedValue, errMalformedValue} {
		if errors.Is(err, known) {
			return strings.TrimPrefix(known.Error(), errUndecryptable.Error()+": ")
		}
	}
	return "value does not open"
}

// readArtifactRing reads the current table entry as ring rows.
func readArtifactRing(a *Artifact, e Entry) ([]encryption.WrappedKey, error) {
	idx := map[string]int{}
	for i, c := range e.Columns {
		idx[strings.ToLower(c)] = i
	}
	for _, c := range []string{"kid", "kind", "wrapped", "state"} {
		if _, ok := idx[c]; !ok {
			return nil, fmt.Errorf("%w: the export's key ring has no %s column", ErrDamaged, c)
		}
	}
	var out []encryption.WrappedKey
	for {
		row, err := a.Row()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		k := encryption.WrappedKey{
			Kid: text(row[idx["kid"]]), Kind: encryption.KeyKind(text(row[idx["kind"]])),
			Wrapped: text(row[idx["wrapped"]]), State: text(row[idx["state"]]),
		}
		out = append(out, k)
	}
}

func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

// targetRing reads the target's ring rows; an instance without the table (or rows) has no ring.
func targetRing(ctx context.Context, database *sql.DB, driver coredb.Driver) ([]encryption.WrappedKey, error) {
	tables, err := coredb.ListTables(ctx, database, driver)
	if err != nil {
		return nil, fmt.Errorf("listing target tables: %w", err)
	}
	found := false
	for _, name := range tables {
		found = found || strings.EqualFold(name, ringKeysTable)
	}
	if !found {
		return nil, nil
	}
	// No LIMIT: the ring must hold every key or values sealed under a missing one stop decrypting.
	rows, err := database.QueryContext(ctx, `SELECT kid, kind, wrapped, state FROM encryption_keys`)
	if err != nil {
		return nil, fmt.Errorf("reading this instance's key ring: %w", err)
	}
	defer func() { logCleanup("rows", rows.Close()) }()
	var out []encryption.WrappedKey
	for rows.Next() {
		var k encryption.WrappedKey
		var kind string
		if err := rows.Scan(&k.Kid, &kind, &k.Wrapped, &k.State); err != nil {
			return nil, fmt.Errorf("reading this instance's key ring: %w", err)
		}
		k.Kind = encryption.KeyKind(kind)
		out = append(out, k)
	}
	return out, rows.Err()
}

// ringOpensWith reports whether the target holds a ring that loads with master (the export's
// master key, which a full restore puts in place); no ring, or one that does not load, is false.
func ringOpensWith(ctx context.Context, t Target, master []byte) (bool, error) {
	keys, err := targetRing(ctx, t.DB, t.Driver)
	if err != nil || len(keys) == 0 || len(master) == 0 {
		return false, err
	}
	enc, err := encryption.New("", base64.StdEncoding.EncodeToString(master))
	if err != nil {
		return false, fmt.Errorf("loading the export's key: %w", err)
	}
	return enc.LoadRing(keys) == nil, nil
}

// reencrypter moves copied values from the export's keys to the target's: from holds the
// export's master key and ring, to the target's; either may have no ring (a pre-release instance).
type reencrypter struct{ from, to *encryption.Service }

func newReencrypter(fromKey, fromPrevious []byte, fromRing []encryption.WrappedKey, toKey []byte, toRing []encryption.WrappedKey) (*reencrypter, error) {
	f, err := encryption.New("", base64.StdEncoding.EncodeToString(fromKey))
	if err != nil {
		return nil, fmt.Errorf("loading the export's key: %w", err)
	}
	if len(fromPrevious) > 0 {
		if err := f.SetPreviousMaster(fromPrevious); err != nil {
			return nil, fmt.Errorf("loading the export's previous key: %w", err)
		}
	}
	if len(fromRing) > 0 {
		if err := f.LoadRing(fromRing); err != nil {
			return nil, &ArtifactError{Err: fmt.Errorf("%w: the export's key ring does not open with its key: %w", ErrDamaged, err)}
		}
	}
	tgt, err := encryption.New("", base64.StdEncoding.EncodeToString(toKey))
	if err != nil {
		return nil, fmt.Errorf("loading this instance's key: %w", err)
	}
	if len(toRing) > 0 {
		if err := tgt.LoadRing(toRing); err != nil {
			return nil, fmt.Errorf("loading this instance's key ring: %w", err)
		}
	}
	return &reencrypter{from: f, to: tgt}, nil
}

// convertRow re-seals every sealed value of one artifact row in place and names the column
// of the first value it cannot convert.
func (r *reencrypter) convertRow(table string, cols []string, row []any) (string, error) {
	// Audit rows are covered by the hash chain, so they are copied verbatim: a re-sealed value
	// would break every link after it. An audit row never stores a secret it needs to open again.
	if CategoryOf(table) == CategoryAudit {
		return "", nil
	}
	for i, c := range cols {
		s, ok := row[i].(string)
		if !ok || !strings.Contains(s, "enc:") {
			continue
		}
		var out string
		var err error
		if aadCol, vault := vaultCells[strings.ToLower(table)+"."+strings.ToLower(c)]; vault {
			out, err = r.vault(s, rowText(cols, row, aadCol))
		} else {
			out, err = r.cell(s)
		}
		if err != nil {
			return c, err
		}
		row[i] = out
	}
	if f, ok := fingerprintOf(table); ok {
		if err := r.refingerprint(f, cols, row); err != nil {
			return f.token, err
		}
	}
	return "", nil
}

// refingerprint replaces a copied digest with the target's digest of the same token, read back
// from the value convertRow just sealed for the target. A row with no token or no digest is left
// as it is; the plan warns about the former (fingerprints_reissue), and an empty digest is filled
// in by the owning module's own backfill at start.
func (r *reencrypter) refingerprint(f fingerprint, cols []string, row []any) error {
	ti, hi := colIndex(cols, f.token), colIndex(cols, f.hash)
	if ti < 0 || hi < 0 || text(row[ti]) == "" || text(row[hi]) == "" {
		return nil
	}
	plain, err := r.to.Decrypt(text(row[ti]))
	if err != nil {
		return fmt.Errorf("%w: %w", errUndecryptable, err)
	}
	row[hi] = r.to.StableHash(plain)
	return nil
}

func colIndex(cols []string, name string) int {
	for i, c := range cols {
		if strings.EqualFold(c, name) {
			return i
		}
	}
	return -1
}

func rowText(cols []string, row []any, name string) string {
	if i := colIndex(cols, name); i >= 0 {
		return text(row[i])
	}
	return ""
}

// unfingerprintable counts the current table entry's rows whose digest cannot be recomputed
// because the row carries a digest but no token to derive it from.
func unfingerprintable(a *Artifact, e Entry, f fingerprint) (int, error) {
	ti, hi := colIndex(e.Columns, f.token), colIndex(e.Columns, f.hash)
	if ti < 0 || hi < 0 {
		return 0, nil
	}
	n := 0
	for {
		row, err := a.Row()
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		if text(row[hi]) != "" && text(row[ti]) == "" {
			n++
		}
	}
}

// vault re-seals a vault value as v2a bound to its secret on the target (v1 while the target
// has no ring); a v2 value in a vault row is refused, as the vault itself refuses it.
func (r *reencrypter) vault(v, secretID string) (string, error) {
	if !encryption.IsEncrypted(v) {
		return v, nil
	}
	if secretID == "" {
		return "", errMissingSecretID
	}
	aad := vaultAAD(secretID)
	plain, err := r.from.DecryptWithAAD(v, aad)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errUndecryptable, err)
	}
	if encryption.IsEncrypted(plain) {
		return "", errNestedValue
	}
	out, err := r.to.EncryptWithAAD(plain, aad)
	if errors.Is(err, encryption.ErrNoRing) {
		out, err = r.to.EncryptMaster(plain)
	}
	if err != nil {
		return "", err
	}
	if back, err := r.to.DecryptWithAAD(out, aad); err != nil || back != plain {
		return "", errors.New("a re-sealed vault value does not open to the same plaintext")
	}
	return out, nil
}

// cell converts a non-vault cell: one whole sealed value, a JSON object whose string values
// are sealed, or text with sealed values inside it.
func (r *reencrypter) cell(s string) (string, error) {
	t := strings.TrimSpace(s)
	if wholeSealed(t) {
		return r.one(t)
	}
	if strings.HasPrefix(t, "{") {
		if out, ok, err := r.jsonMap(t); ok {
			return out, err
		}
	}
	return r.embedded(s)
}

// wholeSealed reports whether t is a single sealed value with nothing around it.
func wholeSealed(t string) bool {
	return encryption.IsEncrypted(t) && !strings.ContainsAny(t, " \t\r\n\"{}[],")
}

// one opens a v1 or v2 value with the export's keys and seals it with the target's active key.
func (r *reencrypter) one(v string) (string, error) {
	switch _, format := encryption.KidOf(v); format {
	case "v2a":
		return "", errVaultOutsideVault
	case "":
		return "", errMalformedValue
	}
	plain, err := r.from.Decrypt(v)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errUndecryptable, err)
	}
	if encryption.IsEncrypted(plain) {
		return "", errNestedValue
	}
	out, err := r.to.Encrypt(plain)
	if err != nil {
		return "", err
	}
	if back, err := r.to.Decrypt(out); err != nil || back != plain {
		return "", errors.New("a re-sealed value does not open to the same plaintext")
	}
	return out, nil
}

// jsonMap converts a JSON object's sealed string values (identity provider config keeps its
// extra v1 wrapper only while the value stays v1); ok is false when t is not a JSON object.
func (r *reencrypter) jsonMap(t string) (string, bool, error) {
	m, isObject := jsonObject(t)
	if !isObject {
		return "", false, nil
	}
	changed := false
	// bounded by the keys of one stored object
	for key, raw := range m {
		if !bytes.Contains(raw, []byte("enc:")) {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) != nil {
			out, err := r.embedded(string(raw))
			if err != nil {
				return "", true, err
			}
			if out != string(raw) {
				m[key], changed = json.RawMessage(out), true
			}
			continue
		}
		out, err := r.mapValue(s)
		if err != nil {
			return "", true, err
		}
		if out == s {
			continue
		}
		enc, err := marshalJSON(out)
		if err != nil {
			return "", true, err
		}
		m[key], changed = enc, true
	}
	if !changed {
		return t, true, nil
	}
	out, err := marshalJSON(m)
	if err != nil {
		return "", true, err
	}
	return string(out), true, nil
}

// jsonObject parses t as a JSON object; anything else is text to the caller, not a failure.
func jsonObject(t string) (map[string]json.RawMessage, bool) {
	var m map[string]json.RawMessage
	return m, json.Unmarshal([]byte(t), &m) == nil && m != nil
}

func (r *reencrypter) mapValue(s string) (string, error) {
	inner, wrapped := s, false
	if rest := strings.TrimPrefix(s, v1Wrapper); rest != s && encryption.IsEncrypted(rest) {
		inner, wrapped = rest, true
	}
	if !wholeSealed(inner) {
		return r.embedded(s)
	}
	out, err := r.one(inner)
	if err != nil {
		return "", err
	}
	if _, format := encryption.KidOf(out); wrapped && format == "v1" {
		out = v1Wrapper + out
	}
	return out, nil
}

// marshalJSON encodes without HTML escaping, so untouched values keep their spelling.
func marshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// sealedToken finds a sealed value inside larger text.
var sealedToken = regexp.MustCompile(`enc:v(?:1|2a?:[0-9A-Za-z_-]+):[A-Za-z0-9+/]+={0,2}`)

// embedded converts sealed values inside text. A ring value must convert, since it never opens
// under the target's keys otherwise; an embedded v1 match that does not open is left as it was,
// because prose can spell "enc:v1:" and the restore never refused such text before the ring.
func (r *reencrypter) embedded(text string) (string, error) {
	var firstErr error
	out := sealedToken.ReplaceAllStringFunc(text, func(tok string) string {
		if firstErr != nil {
			return tok
		}
		conv, err := r.one(tok)
		if err != nil {
			if _, format := encryption.KidOf(tok); format == "v1" && !errors.Is(err, errNestedValue) {
				return tok
			}
			firstErr = err
			return tok
		}
		return conv
	})
	if firstErr != nil {
		return "", firstErr
	}
	return out, nil
}
