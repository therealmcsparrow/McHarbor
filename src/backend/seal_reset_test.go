// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

func sealedInstall(t *testing.T, dir string) {
	t.Helper()
	database, err := db.OpenSQLite(filepath.Join(dir, "mcharbor.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { closeutil.Report(database.Close(), "database") }()
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	seal := func(v string) string {
		out, err := enc.Encrypt(v)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'carlo', 'x')`, nil},
		{`INSERT INTO user_mfa (user_id, enabled, secret_encrypted, recovery_codes_encrypted) VALUES ('u1', 1, ?, '')`, []any{seal("totp")}},
		{`INSERT INTO registries (id, name, url, username, password) VALUES ('r1', 'ghcr', 'https://ghcr.io', 'bot', ?)`, []any{seal("pw")}},
		{`INSERT INTO workflows (id, name, status, canvas_data, created_at, updated_at) VALUES ('w1', 'nightly', 'active', ?, 'x', 'x')`, []any{seal(`{"nodes":[1]}`)}},
		{`INSERT INTO secrets (id, name, scope_key, value) VALUES ('s1', 'DB_PASSWORD', 'global', ?)`, []any{seal("vault")}},
		{`CREATE TABLE plugin_demo_things (id TEXT PRIMARY KEY, config TEXT)`, nil},
		{`INSERT INTO plugin_demo_things VALUES ('p1', ?), ('p2', '{"host":"nas"}')`, []any{seal("token")}},
		{`INSERT INTO cluster_state (id, name, value, created_at, updated_at) VALUES ('c', 'encryption_key_check', 'old', 'x', 'x')`, nil},
		{`INSERT INTO encryption_keys (id, kid, kind, wrapped, state, active_slot, created_at, updated_at) VALUES ('k', 'kid1', 'data', 'w', 'active', 'data', 'x', 'x')`, nil},
		{`INSERT INTO seal_config (id, state, mode, seal_id, master_check, created_at, updated_at) VALUES (?, 'enabled', 'passphrase', 'seal1', 'mc', 'x', 'x')`, []any{unseal.ConfigRowID}},
		{`INSERT INTO seal_envelopes (id, seal_id, kind, wrapped, created_at, updated_at) VALUES ('e1', 'seal1', 'passphrase', 'w', 'x', 'x')`, nil},
	} {
		if _, err := database.Exec(q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
}

func scalar(t *testing.T, database *sql.DB, q string) string {
	t.Helper()
	var v string
	if err := database.QueryRow(q).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

// TestSealResetDestroysOnlySealedValues guards the last resort: it asks twice, it changes nothing until
// then, and afterwards the install has a new key, no seal, no unreadable credential and its other data.
func TestSealResetDestroysOnlySealedValues(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	t.Setenv("DATABASE_PATH", filepath.Join(dir, "mcharbor.db"))
	for _, k := range []string{"MCHARBOR_SECRET", "ENCRYPTION_KEY", "MCHARBOR_DB_DRIVER"} {
		t.Setenv(k, "")
	}
	t.Setenv("TLS_ENABLED", "false")
	t.Setenv("PORT", "1")
	sealedInstall(t, dir)

	var out, errOut bytes.Buffer
	if code := runSealReset(nil, strings.NewReader("RESET\n"), &out, &errOut); code != 2 {
		t.Fatalf("without the flag: exit %d", code)
	}
	if code := runSealReset([]string{"--i-understand-data-loss"}, strings.NewReader("yes\n"), &out, &errOut); code != 1 {
		t.Fatalf("without the typed word: exit %d", code)
	}
	database, err := db.OpenSQLite(filepath.Join(dir, "mcharbor.db"))
	if err != nil {
		t.Fatal(err)
	}
	if n := scalar(t, database, `SELECT COUNT(*) FROM seal_envelopes`); n != "1" || encryption.KeyFileExists(dir) {
		t.Fatalf("a refused reset changed the install: %s envelopes, key file %v", n, encryption.KeyFileExists(dir))
	}
	closeutil.Report(database.Close(), "database")

	errOut.Reset()
	if code := runSealReset([]string{"--i-understand-data-loss"}, strings.NewReader("RESET\n"), &out, &errOut); code != 0 {
		t.Fatalf("seal-reset: exit %d\n%s", code, errOut.String())
	}
	if database, err = db.OpenSQLite(filepath.Join(dir, "mcharbor.db")); err != nil {
		t.Fatal(err)
	}
	defer func() { closeutil.Report(database.Close(), "database") }()
	for q, want := range map[string]string{
		`SELECT state FROM seal_config`:                                                          "disabled",
		`SELECT COUNT(*) FROM seal_envelopes`:                                                    "0",
		`SELECT COUNT(*) FROM encryption_keys`:                                                   "0",
		`SELECT COUNT(*) FROM cluster_state WHERE name = 'encryption_key_check'`:                 "0",
		`SELECT COUNT(*) FROM user_mfa`:                                                          "0",
		`SELECT username || ':' || password FROM registries WHERE id = 'r1'`:                     "bot:",
		`SELECT status || canvas_data FROM workflows WHERE id = 'w1'`:                            `inactive{"nodes":[],"edges":[]}`,
		`SELECT config FROM plugin_demo_things WHERE id = 'p1'`:                                  "",
		`SELECT config FROM plugin_demo_things WHERE id = 'p2'`:                                  `{"host":"nas"}`,
		`SELECT username FROM users WHERE id = 'u1'`:                                             "carlo",
		`SELECT COUNT(*) FROM secrets WHERE name = 'DB_PASSWORD' AND value LIKE 'enc:%'`:         "1",
		`SELECT COUNT(*) FROM audit_logs WHERE action = 'seal.reset' AND details LIKE '%reset%'`: "1",
	} {
		if got := scalar(t, database, q); got != want {
			t.Errorf("%s = %q, want %q", q, got, want)
		}
	}
	key, src, err := encryption.LoadMaster(dir, "")
	if err != nil || len(key) != 32 || src != encryption.MasterSourceDataDir {
		t.Fatalf("the next start finds no usable key: %d bytes from %q, %v", len(key), src, err)
	}
	if code := runSealReset([]string{"--i-understand-data-loss"}, strings.NewReader("RESET\n"), &out, &errOut); code != 1 {
		t.Fatalf("a second reset with the seal off: exit %d", code)
	}
}
