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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ringSchema mirrors modules/encryptionkeys/migrations (182 + 183); core tests cannot register a
// module's migrations, so the tables are created by hand.
var ringSchema = []string{
	`CREATE TABLE IF NOT EXISTS encryption_keys (id TEXT PRIMARY KEY, kid TEXT NOT NULL UNIQUE, kind TEXT NOT NULL,
		wrapped TEXT NOT NULL, state TEXT NOT NULL, active_slot TEXT NOT NULL UNIQUE, created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL, activated_at TEXT, retired_at TEXT, clean_since TEXT)`,
	`CREATE TABLE IF NOT EXISTS encryption_rekey_runs (id TEXT PRIMARY KEY, status TEXT NOT NULL, total INTEGER NOT NULL DEFAULT 0,
		done INTEGER NOT NULL DEFAULT 0, failed INTEGER NOT NULL DEFAULT 0, plugin_unconverted INTEGER NOT NULL DEFAULT 0,
		started_at TEXT NOT NULL, finished_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
		reason TEXT NOT NULL DEFAULT '', skipped_tables INTEGER NOT NULL DEFAULT 0, active_slot TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS encryption_rekey_progress (id TEXT PRIMARY KEY, run_id TEXT NOT NULL, table_name TEXT NOT NULL,
		column_name TEXT NOT NULL, last_row_id TEXT NOT NULL DEFAULT '', done INTEGER NOT NULL DEFAULT 0,
		failed INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, finished_at TEXT)`,
}

const pluginTable = `CREATE TABLE IF NOT EXISTS plugin_demo_items (id TEXT PRIMARY KEY, token TEXT, created_at TEXT, updated_at TEXT)`

func storedRing(t *testing.T, database *sql.DB) []encryption.WrappedKey {
	t.Helper()
	rows, err := database.Query(`SELECT kid, kind, wrapped, state FROM encryption_keys ORDER BY created_at, kid`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	var out []encryption.WrappedKey
	for rows.Next() {
		var k encryption.WrappedKey
		var kind string
		if err := rows.Scan(&k.Kid, &kind, &k.Wrapped, &k.State); err != nil {
			t.Fatal(err)
		}
		k.Kind = encryption.KeyKind(kind)
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (in *instance) insertKey(t *testing.T, kind encryption.KeyKind) string {
	t.Helper()
	kid, wrapped, raw, err := in.enc.WrapNewKey(kind)
	clear(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	in.exec(t, `INSERT INTO encryption_keys (id, kid, kind, wrapped, state, active_slot, created_at, updated_at) VALUES (?, ?, ?, ?, 'active', ?, ?, ?)`,
		xid.New().String(), kid, string(kind), wrapped, string(kind), now, now)
	return kid
}

// createRing is what first boot does: one active data key and one active hmac key, loaded.
func (in *instance) createRing(t *testing.T) string {
	t.Helper()
	for _, q := range ringSchema {
		in.exec(t, q)
	}
	kid := in.insertKey(t, encryption.KindData)
	in.insertKey(t, encryption.KindHMAC)
	if err := in.enc.LoadRing(storedRing(t, in.db)); err != nil {
		t.Fatal(err)
	}
	return kid
}

// rotate makes a new active data key and leaves the old one retiring, as a rotation does.
func (in *instance) rotate(t *testing.T) string {
	t.Helper()
	old := in.enc.ActiveKid()
	in.exec(t, `UPDATE encryption_keys SET state = 'retiring', active_slot = kid WHERE kid = ?`, old)
	kid := in.insertKey(t, encryption.KindData)
	if err := in.enc.LoadRing(storedRing(t, in.db)); err != nil {
		t.Fatal(err)
	}
	return kid
}

func (in *instance) seal(t *testing.T, plain string) string {
	t.Helper()
	v, err := in.enc.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (in *instance) sealMaster(t *testing.T, plain string) string {
	t.Helper()
	v, err := in.enc.EncryptMaster(plain)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (in *instance) sealVault(t *testing.T, plain, secretID string) string {
	t.Helper()
	v, err := in.enc.EncryptWithAAD(plain, "secret:"+secretID)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (in *instance) cell(t *testing.T, q string, args ...any) string {
	t.Helper()
	var v string
	if err := in.db.QueryRow(q, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

func (in *instance) export(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := Export(context.Background(), in.source(), &buf, ExportOptions{Secret: Secret{Passphrase: passphrase}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// idpConfig is identity provider config: a v1 value carries the historical extra `enc:v1:`
// wrapper, a ring value is stored bare.
func idpConfig(t *testing.T, wrappedV1, bareRing string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"client_secret": "enc:v1:" + wrappedV1, "signing_key": bareRing, "issuer": "https://idp.example"})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// seedRingSource is an instance that rotated once: values under the retiring key, the active
// key and the master key, in every shape a restore must convert.
func seedRingSource(t *testing.T) *instance {
	t.Helper()
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.createRing(t)
	src.exec(t, pluginTable)
	beforeRotation := src.seal(t, "old-key-value")
	pluginOld := src.seal(t, "plugin-token")
	src.rotate(t)
	src.exec(t, `INSERT INTO settings (id, key, value) VALUES ('st1', 'smtp_password', ?), ('st2', 'api_token', ?), ('st3', 'legacy', ?)`,
		beforeRotation, src.seal(t, "new-key-value"), src.sealMaster(t, "legacy-value"))
	src.exec(t, `INSERT INTO secrets (id, name, scope_key, value) VALUES ('s1', 'db', 'global:db', ?)`, src.sealVault(t, "vault-now", "s1"))
	src.exec(t, `INSERT INTO secret_versions (id, secret_id, version, value) VALUES ('sv1', 's1', 1, ?)`, src.sealVault(t, "vault-before", "s1"))
	src.exec(t, `INSERT INTO identity_providers (id, name, provider_type, client_id, client_secret, config) VALUES ('idp1', 'corp', 'oidc', 'cid', '', ?)`,
		idpConfig(t, src.sealMaster(t, "idp-v1"), src.seal(t, "idp-ring")))
	src.exec(t, `INSERT INTO plugin_demo_items (id, token) VALUES ('p1', ?)`, pluginOld)
	src.exec(t, `INSERT INTO encryption_rekey_runs (id, status, started_at, created_at, updated_at, active_slot) VALUES ('run1', 'done', 'x', 'x', 'x', 'run1')`)
	src.exec(t, `INSERT INTO cluster_state (id, name, value) VALUES ('cs1', 'encryption_key_check', 'source-digest')`)
	return src
}

// openAll checks every seeded value against enc, with the vault values under their secret id.
func openAll(t *testing.T, in *instance, enc *encryption.Service) {
	t.Helper()
	for key, want := range map[string]string{"smtp_password": "old-key-value", "api_token": "new-key-value", "legacy": "legacy-value"} {
		if got, err := enc.Decrypt(in.value(t, key)); err != nil || got != want {
			t.Fatalf("settings %s = %q, %v; want %q", key, got, err, want)
		}
	}
	if got, err := enc.DecryptWithAAD(in.cell(t, `SELECT value FROM secrets WHERE id = 's1'`), "secret:s1"); err != nil || got != "vault-now" {
		t.Fatalf("secrets.value = %q, %v", got, err)
	}
	if got, err := enc.DecryptWithAAD(in.cell(t, `SELECT value FROM secret_versions WHERE id = 'sv1'`), "secret:s1"); err != nil || got != "vault-before" {
		t.Fatalf("secret_versions.value = %q, %v", got, err)
	}
	var cfg map[string]string
	if err := json.Unmarshal([]byte(in.cell(t, `SELECT config FROM identity_providers WHERE id = 'idp1'`)), &cfg); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"client_secret": "idp-v1", "signing_key": "idp-ring"} {
		if got, err := enc.Decrypt(strings.TrimPrefix(cfg[key], "enc:v1:")); err != nil || got != want {
			t.Fatalf("identity config %s = %q, %v; want %q", key, got, err, want)
		}
	}
	if cfg["issuer"] != "https://idp.example" {
		t.Fatalf("a plain config value changed: %q", cfg["issuer"])
	}
	if got, err := enc.Decrypt(in.cell(t, `SELECT token FROM plugin_demo_items WHERE id = 'p1'`)); err != nil || got != "plugin-token" {
		t.Fatalf("plugin cell = %q, %v", got, err)
	}
}

// boot opens the restored data directory the way startup does: the key file, then the ring rows.
func boot(t *testing.T, in *instance) *encryption.Service {
	t.Helper()
	key, err := os.ReadFile(filepath.Join(in.dir, ".encryption_key"))
	if err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New("", base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	if keys := storedRing(t, in.db); len(keys) > 0 {
		if err := enc.LoadRing(keys); err != nil {
			t.Fatalf("the restored ring does not load with the restored master key: %v", err)
		}
	}
	return enc
}

var allCategories = []string{CategoryAccess, CategoryEnvironments, CategoryAutomation, CategoryStacks, CategorySecrets,
	CategorySettings, CategoryPlugins, CategoryOther}

func TestFullRestoreAfterRotation(t *testing.T) {
	src := seedRingSource(t)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	freshKid := dst.createRing(t)
	dst.exec(t, pluginTable)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeFull, Actor: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	enc := boot(t, dst)
	if enc.KnowsKid(freshKid) {
		t.Fatal("the fresh instance's own key survived a full restore")
	}
	if !enc.KnowsKid(src.enc.ActiveKid()) || enc.ActiveKid() != src.enc.ActiveKid() {
		t.Fatal("the restored ring is not the backup's ring")
	}
	openAll(t, dst, enc)
}

func TestSelectiveRestoreReencryptsWithTargetRing(t *testing.T) {
	src := seedRingSource(t)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	targetKid := dst.createRing(t)
	dst.exec(t, pluginTable)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: allCategories, Actor: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	openAll(t, dst, dst.enc)

	for _, q := range []string{
		`SELECT value FROM settings WHERE key = 'smtp_password'`, `SELECT value FROM settings WHERE key = 'legacy'`,
		`SELECT token FROM plugin_demo_items WHERE id = 'p1'`,
	} {
		if kid, format := encryption.KidOf(dst.cell(t, q)); kid != targetKid || format != "v2" {
			t.Fatalf("%s: sealed %s under %q, want v2 under the target's active key", q, format, kid)
		}
	}
	for _, q := range []string{`SELECT value FROM secrets WHERE id = 's1'`, `SELECT value FROM secret_versions WHERE id = 'sv1'`} {
		v := dst.cell(t, q)
		if kid, format := encryption.KidOf(v); kid != targetKid || format != "v2a" {
			t.Fatalf("%s: sealed %s under %q, want v2a under the target's active key", q, format, kid)
		}
		if _, err := dst.enc.DecryptWithAAD(v, "secret:other"); err == nil {
			t.Fatalf("%s opens for another secret id", q)
		}
	}
	var cfg map[string]string
	if err := json.Unmarshal([]byte(dst.cell(t, `SELECT config FROM identity_providers WHERE id = 'idp1'`)), &cfg); err != nil {
		t.Fatal(err)
	}
	if kid, format := encryption.KidOf(cfg["client_secret"]); kid != targetKid || format != "v2" {
		t.Fatalf("identity client_secret: %s under %q, want a bare v2 value", format, kid)
	}
}

func TestSelectiveRestoreNeverCopiesKeyRows(t *testing.T) {
	src := seedRingSource(t)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)
	dst.exec(t, pluginTable)
	dst.exec(t, `INSERT INTO cluster_state (id, name, value) VALUES ('cs9', 'encryption_key_check', 'target-digest')`)
	before := storedRing(t, dst.db)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: allCategories, Actor: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	after := storedRing(t, dst.db)
	if !slices.Equal(before, after) {
		t.Fatalf("a selective restore changed the key ring:\nbefore %v\nafter  %v", kids(before), kids(after))
	}
	var runs int
	if err := dst.db.QueryRow(`SELECT COUNT(*) FROM encryption_rekey_runs`).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("re-encryption runs were copied from the backup: %d %v", runs, err)
	}
	if got := dst.cell(t, `SELECT value FROM cluster_state WHERE name = 'encryption_key_check'`); got != "target-digest" {
		t.Fatalf("the key check digest was replaced by the backup's: %q", got)
	}
	if err := boot(t, dst).LoadRing(after); err != nil {
		t.Fatalf("the target's ring no longer loads: %v", err)
	}
}

func kids(keys []encryption.WrappedKey) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.Kid+"/"+k.State)
	}
	return out
}

// seedPreRelease is an instance from before the key ring: no ring tables, every value v1.
func seedPreRelease(t *testing.T) *instance {
	t.Helper()
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.exec(t, `INSERT INTO settings (id, key, value) VALUES ('st1', 'smtp_password', ?)`, src.seal(t, "v1-value"))
	src.exec(t, `INSERT INTO secrets (id, name, scope_key, value) VALUES ('s1', 'db', 'global:db', ?)`, src.seal(t, "v1-vault"))
	return src
}

func TestRestorePreReleaseBackup(t *testing.T) {
	src := seedPreRelease(t)
	raw := src.export(t)
	opts := func(mode string) RestoreOptions {
		o := RestoreOptions{Secret: Secret{Passphrase: passphrase}, Mode: mode, Actor: "admin"}
		if mode == ModeSelective {
			o.Categories = []string{CategorySettings, CategorySecrets}
		}
		return o
	}

	t.Run("full", func(t *testing.T) {
		dst := newInstance(t, 2, "target-secret", "TARGET CA")
		dst.createRing(t)
		if _, err := Restore(context.Background(), dst.target(), opener(raw), opts(ModeFull)); err != nil {
			t.Fatal(err)
		}
		if keys := storedRing(t, dst.db); len(keys) != 0 {
			t.Fatalf("the replaced instance's ring was left over a pre-release restore: %v", kids(keys))
		}
		enc := boot(t, dst)
		if got, err := enc.Decrypt(dst.value(t, "smtp_password")); err != nil || got != "v1-value" {
			t.Fatalf("v1 value after a full restore: %q %v", got, err)
		}
		if got, err := enc.DecryptWithAAD(dst.cell(t, `SELECT value FROM secrets WHERE id = 's1'`), "secret:s1"); err != nil || got != "v1-vault" {
			t.Fatalf("v1 vault value after a full restore: %q %v", got, err)
		}
	})

	t.Run("selective onto a ring", func(t *testing.T) {
		dst := newInstance(t, 2, "target-secret", "TARGET CA")
		kid := dst.createRing(t)
		if _, err := Restore(context.Background(), dst.target(), opener(raw), opts(ModeSelective)); err != nil {
			t.Fatal(err)
		}
		v := dst.value(t, "smtp_password")
		if k, f := encryption.KidOf(v); k != kid || f != "v2" {
			t.Fatalf("a v1 value was not moved to the target's ring: %s %q", f, k)
		}
		if got, err := dst.enc.Decrypt(v); err != nil || got != "v1-value" {
			t.Fatalf("%q %v", got, err)
		}
		vault := dst.cell(t, `SELECT value FROM secrets WHERE id = 's1'`)
		if k, f := encryption.KidOf(vault); k != kid || f != "v2a" {
			t.Fatalf("a v1 vault value was not sealed as v2a: %s %q", f, k)
		}
		if got, err := dst.enc.DecryptWithAAD(vault, "secret:s1"); err != nil || got != "v1-vault" {
			t.Fatalf("%q %v", got, err)
		}
	})

	t.Run("selective without a ring", func(t *testing.T) {
		dst := newInstance(t, 2, "target-secret", "TARGET CA")
		if _, err := Restore(context.Background(), dst.target(), opener(raw), opts(ModeSelective)); err != nil {
			t.Fatal(err)
		}
		v := dst.value(t, "smtp_password")
		if _, f := encryption.KidOf(v); f != "v1" {
			t.Fatalf("a target without a ring got %s", f)
		}
		if got, err := dst.enc.Decrypt(v); err != nil || got != "v1-value" {
			t.Fatalf("%q %v", got, err)
		}
		if got, err := dst.enc.DecryptWithAAD(dst.cell(t, `SELECT value FROM secrets WHERE id = 's1'`), "secret:s1"); err != nil || got != "v1-vault" {
			t.Fatalf("%q %v", got, err)
		}
	})
}

// TestFullRestoreKeepsTargetRingThatOpens: a pre-release export restored onto an instance with
// the same master key keeps that instance's ring, so v2 values in a table the export does not
// hold (a plugin installed only here) still open after the restart.
func TestFullRestoreKeepsTargetRingThatOpens(t *testing.T) {
	src := seedPreRelease(t)
	raw := src.export(t)
	dst := newInstance(t, 1, "target-secret", "TARGET CA")
	dst.createRing(t)
	dst.exec(t, `CREATE TABLE plugin_local_items (id TEXT PRIMARY KEY, token TEXT)`)
	dst.exec(t, `INSERT INTO plugin_local_items (id, token) VALUES ('l1', ?)`, dst.seal(t, "local-only"))
	before := storedRing(t, dst.db)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeFull, Actor: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	if after := storedRing(t, dst.db); !slices.Equal(before, after) {
		t.Fatalf("a ring that opens with the restored master was dropped: %v -> %v", kids(before), kids(after))
	}
	enc := boot(t, dst)
	if got, err := enc.Decrypt(dst.cell(t, `SELECT token FROM plugin_local_items WHERE id = 'l1'`)); err != nil || got != "local-only" {
		t.Fatalf("a target-only plugin value no longer opens: %q %v", got, err)
	}
	if got, err := enc.Decrypt(dst.value(t, "smtp_password")); err != nil || got != "v1-value" {
		t.Fatalf("a restored v1 value: %q %v", got, err)
	}
}

func TestFingerprintColumnsMatchSchema(t *testing.T) {
	in := newInstance(t, 1, "s", "CA")
	for _, f := range fingerprintCols {
		cols, err := coredb.TableColumns(context.Background(), in.db, coredb.DriverSQLite, f.table)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []string{f.token, f.hash} {
			if !slices.ContainsFunc(cols, func(have string) bool { return strings.EqualFold(have, c) }) {
				t.Fatalf("%s has no column %s", f.table, c)
			}
		}
	}
}

// TestSelectiveRestoreRefingerprintsTokens: a cross-instance selective restore leaves agent
// tokens and SCIM bearers that authenticate on the target, whose lookups use its own HMAC key.
func TestSelectiveRestoreRefingerprintsTokens(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.createRing(t)
	const agentToken, bearer = "agt_0123456789abcdef", "scim-bearer-secret"
	src.exec(t, `INSERT INTO environments (id, name, connection_type, agent_token, agent_token_hash) VALUES ('e1', 'edge', 'agent', ?, ?)`,
		src.seal(t, agentToken), src.enc.StableHash(agentToken))
	src.exec(t, `INSERT INTO scim_endpoints (id, name, base_url, encrypted_token, token_hash) VALUES ('sc1', 'okta', 'https://scim.example', ?, ?)`,
		src.seal(t, bearer), src.enc.StableHash(bearer))
	src.exec(t, `INSERT INTO scim_endpoints (id, name, base_url, encrypted_token, token_hash) VALUES ('sc2', 'orphan', 'https://scim2.example', '', 'stale-digest')`)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)
	if dst.enc.StableHash(bearer) == src.enc.StableHash(bearer) {
		t.Fatal("the two instances share an HMAC key; the test proves nothing")
	}

	res, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{CategoryEnvironments, CategoryAccess}, Actor: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := dst.db.QueryRow(`SELECT id FROM environments WHERE agent_token_hash = ?`, dst.enc.StableHash(agentToken)).Scan(&id); err != nil || id != "e1" {
		t.Fatalf("the restored agent token does not authenticate on the target: %q %v", id, err)
	}
	if err := dst.db.QueryRow(`SELECT id FROM scim_endpoints WHERE token_hash = ?`, dst.enc.StableHash(bearer)).Scan(&id); err != nil || id != "sc1" {
		t.Fatalf("the restored SCIM bearer does not authenticate on the target: %q %v", id, err)
	}
	if !slices.Contains(res.Plan.Warnings, WarnFingerprintsReissue) {
		t.Fatalf("a digest with no token to recompute it from must warn: %v", res.Plan.Warnings)
	}
}

// TestSelectiveKeepSkipsBadCellOfKeptRow: in keep mode a row the target already has is never
// opened, so a value in it that does not decrypt cannot refuse the restore.
func TestSelectiveKeepSkipsBadCellOfKeptRow(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.createRing(t)
	unknown := "enc:v2:" + xid.New().String() + ":" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 40))
	src.exec(t, `INSERT INTO workflows (id, name, created_at, updated_at) VALUES ('w1', 'nightly', '2026-09-01', '2026-09-01'), ('w2', ?, '2026-09-01', '2026-09-01')`, unknown)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)
	dst.exec(t, `INSERT INTO workflows (id, name, created_at, updated_at) VALUES ('w2', 'mine', '2026-09-01', '2026-09-01')`)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{CategoryAutomation}, Conflict: ConflictKeep, Actor: "admin",
	}); err != nil {
		t.Fatalf("a kept row's value refused the restore: %v", err)
	}
	if dst.cell(t, `SELECT name FROM workflows WHERE id = 'w2'`) != "mine" || dst.cell(t, `SELECT name FROM workflows WHERE id = 'w1'`) != "nightly" {
		t.Fatal("keep mode did not keep the existing row and add the missing one")
	}
}

// TestSelectiveRestoreLeavesAuditRowsVerbatim: audit rows are hash-chained, so a ring value in
// one is copied byte for byte instead of re-sealed (or refused).
func TestSelectiveRestoreLeavesAuditRowsVerbatim(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.createRing(t)
	details := `{"note":"` + src.seal(t, "kept as it was") + `"}`
	src.exec(t, `INSERT INTO audit_logs (id, action, severity, details, timestamp, created_at, updated_at) VALUES ('a1', 'x', 'info', ?, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`, details)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)

	if _, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{CategorySettings}, IncludeAudit: true,
		Actor: "admin", Emit: emit,
	}); err != nil {
		t.Fatal(err)
	}
	if got := dst.cell(t, `SELECT details FROM audit_logs WHERE id = 'a1'`); got != details {
		t.Fatalf("an audit row was rewritten:\n got %s\nwant %s", got, details)
	}
}

func TestSelectiveRestoreUndecryptableCellReported(t *testing.T) {
	src := newInstance(t, 1, "source-secret", "SOURCE CA")
	src.createRing(t)
	unknown := "enc:v2:" + xid.New().String() + ":" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 40))
	src.exec(t, `INSERT INTO settings (id, key, value) VALUES ('st1', 'branding_name', 'Harbor Ops'), ('st2', 'broken', ?)`, unknown)
	raw := src.export(t)
	dst := newInstance(t, 2, "target-secret", "TARGET CA")
	dst.createRing(t)
	dst.exec(t, `INSERT INTO settings (id, key, value) VALUES ('t1', 'branding_name', 'Mine')`)

	_, err := Restore(context.Background(), dst.target(), opener(raw), RestoreOptions{
		Secret: Secret{Passphrase: passphrase}, Mode: ModeSelective, Categories: []string{CategorySettings}, Actor: "admin",
	})
	var refused *RefusedError
	if !errors.As(err, &refused) || !slices.Contains(refused.Reasons, RefuseUndecryptable) {
		t.Fatalf("an undecryptable value must refuse the restore with %q: %v", RefuseUndecryptable, err)
	}
	if strings.Contains(err.Error(), unknown) {
		t.Fatal("the refusal carries the value")
	}
	if got := dst.value(t, "branding_name"); got != "Mine" {
		t.Fatalf("a refused restore wrote to the database: %q", got)
	}
	if got := dst.value(t, "broken"); got != "" {
		t.Fatal("the undecryptable value was written")
	}
}
