// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func convertService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	if _, err := database.Exec(metaDDL); err != nil {
		t.Fatalf("creating secrets_meta: %v", err)
	}
	return svc, database
}

func readRegistryValue(t *testing.T, svc *Service, database *sql.DB, id string) string {
	t.Helper()
	pointer, legacy := registryState(t, database, id)
	got, err := svc.ReadCredential(context.Background(), registryTarget(id), pointer, legacy.String)
	if err != nil {
		t.Fatalf("ReadCredential: %v", err)
	}
	return got
}

func TestConvertLinksExactReference(t *testing.T) {
	svc, database := convertService(t)
	ctx := context.Background()
	sec := createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	seedRegistry(t, svc, database, "reg1", "ghcr", " ${secret:REG_PW} ")
	seedRegistry(t, svc, database, "reg2", "mixed", "prefix ${secret:REG_PW}")

	n, err := svc.ConvertReferenceText(ctx)
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 1", n, err)
	}
	pointer, legacy := registryState(t, database, "reg1")
	if pointer.String != sec.ID || legacy.String != "" {
		t.Fatalf("reg1 pointer=%q legacy=%q; want link to %s and an empty legacy column", pointer.String, legacy.String, sec.ID)
	}
	if got := readRegistryValue(t, svc, database, "reg1"); got != "vault-value" {
		t.Fatalf("ReadCredential after conversion = %q; want the secret's value", got)
	}
	if c := referenceCount(t, database, "secret_id = ? AND resource_type = 'link:registries' AND resource_id = 'reg1' AND field = 'password'", sec.ID); c != 1 {
		t.Fatalf("link reference rows = %d; want 1", c)
	}
	if pointer, _ := registryState(t, database, "reg2"); pointer.Valid && pointer.String != "" {
		t.Fatalf("text around the reference must not convert, pointer=%q", pointer.String)
	}
}

func TestConvertLeavesAmbiguousOrMissing(t *testing.T) {
	withEnvironmentsLinkable(t)
	svc, database := convertService(t)
	ctx := context.Background()
	seedRegistry(t, svc, database, "missing", "m", "${secret:NOPE}")
	seedRegistry(t, svc, database, "envonly", "e", "${secret:ONLY_ENV}")
	createSecret(t, svc, "ONLY_ENV", ScopeEnvironment, "envAAA", "x")
	createSecret(t, svc, "DUP", ScopeGlobal, "", "g")
	createSecret(t, svc, "DUP", ScopeEnvironment, "envAAA", "e")
	enc, err := svc.enc.Encrypt("${secret:DUP}")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if _, err := database.Exec("UPDATE environments SET tls_key = ? WHERE id = 'envAAA'", enc); err != nil {
		t.Fatalf("seeding env key: %v", err)
	}

	n, err := svc.ConvertReferenceText(ctx)
	if err != nil || n != 0 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 0", n, err)
	}
	for _, id := range []string{"missing", "envonly"} {
		pointer, legacy := registryState(t, database, id)
		if (pointer.Valid && pointer.String != "") || legacy.String == "" {
			t.Fatalf("%s must be left untouched, pointer=%q legacy empty=%v", id, pointer.String, legacy.String == "")
		}
	}
	if p := envPointer(t, database, "envAAA", "tls_key_secret_id"); p.Valid && p.String != "" {
		t.Fatalf("an ambiguous name must not link, pointer=%q", p.String)
	}
}

func TestConvertHandlesAdoptedSystemValue(t *testing.T) {
	svc, database := convertService(t)
	ctx := context.Background()
	sec := createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	seedRegistry(t, svc, database, "reg1", "ghcr", "${secret:REG_PW}")
	if err := svc.AdoptAll(ctx); err != nil {
		t.Fatalf("AdoptAll: %v", err)
	}
	if pointer, _ := registryState(t, database, "reg1"); pointer.String == "" || pointer.String == sec.ID {
		t.Fatalf("fixture must start adopted as a system secret, pointer=%q", pointer.String)
	}

	n, err := svc.ConvertReferenceText(ctx)
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 1", n, err)
	}
	if pointer, _ := registryState(t, database, "reg1"); pointer.String != sec.ID {
		t.Fatalf("pointer = %q; want the user secret %s", pointer.String, sec.ID)
	}
	if got := readRegistryValue(t, svc, database, "reg1"); got != "vault-value" {
		t.Fatalf("ReadCredential = %q; want the secret's value", got)
	}
}

func TestConvertIsIdempotent(t *testing.T) {
	svc, database := convertService(t)
	ctx := context.Background()
	createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	seedRegistry(t, svc, database, "reg1", "ghcr", "${secret:REG_PW}")

	first, err := svc.ConvertReferenceText(ctx)
	if err != nil || first != 1 {
		t.Fatalf("first run = %d, %v; want 1", first, err)
	}
	second, err := svc.ConvertReferenceText(ctx)
	if err != nil || second != 0 {
		t.Fatalf("second run = %d, %v; want 0", second, err)
	}
	if c := referenceCount(t, database, "resource_type = 'link:registries'"); c != 1 {
		t.Fatalf("link reference rows = %d; want 1", c)
	}
}

func TestConvertRunsBeforeAdopt(t *testing.T) {
	svc, database := convertService(t)
	ctx := context.Background()
	sec := createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	seedRegistry(t, svc, database, "reg1", "ghcr", "${secret:REG_PW}")
	for _, stmt := range []string{
		"CREATE TABLE adopt_log (secret_id TEXT)",
		"CREATE TRIGGER adopt_log_t AFTER INSERT ON secrets WHEN NEW.system = 1 BEGIN INSERT INTO adopt_log VALUES (NEW.id); END",
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	if err := svc.BootAdopt(ctx); err != nil {
		t.Fatalf("BootAdopt: %v", err)
	}
	if pointer, _ := registryState(t, database, "reg1"); pointer.String != sec.ID {
		t.Fatalf("pointer = %q; want the user secret %s", pointer.String, sec.ID)
	}
	var adopted int
	if err := database.QueryRow("SELECT COUNT(*) FROM adopt_log").Scan(&adopted); err != nil {
		t.Fatalf("reading adopt log: %v", err)
	}
	if adopted != 0 {
		t.Fatalf("%d system secret(s) were created: the reference text was adopted before it was converted", adopted)
	}
}

func TestConvertSkipsNonLinkableEnvironments(t *testing.T) {
	svc, database := convertService(t)
	ctx := context.Background()
	createSecret(t, svc, "ENV_KEY", ScopeGlobal, "", "k")
	enc, err := svc.enc.Encrypt("${secret:ENV_KEY}")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if _, err := database.Exec("UPDATE environments SET ssh_key = ? WHERE id = 'envAAA'", enc); err != nil {
		t.Fatalf("seeding env key: %v", err)
	}

	n, err := svc.ConvertReferenceText(ctx)
	if err != nil || n != 0 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 0", n, err)
	}
	var got string
	var pointer sql.NullString
	if err := database.QueryRow("SELECT ssh_key, ssh_key_secret_id FROM environments WHERE id = 'envAAA'").Scan(&got, &pointer); err != nil {
		t.Fatalf("reading env: %v", err)
	}
	if got != enc || pointer.Valid {
		t.Fatalf("a non-linkable environment column must be untouched")
	}
}

func TestConvertEnvironmentScopeWhenLinkable(t *testing.T) {
	withEnvironmentsLinkable(t)
	svc, database := convertService(t)
	sec := createSecret(t, svc, "ENV_KEY", ScopeEnvironment, "envAAA", "k")
	enc, err := svc.enc.Encrypt("${secret:ENV_KEY}")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if _, err := database.Exec("UPDATE environments SET tls_key = ? WHERE id = 'envAAA'", enc); err != nil {
		t.Fatalf("seeding env key: %v", err)
	}
	n, err := svc.ConvertReferenceText(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 1", n, err)
	}
	if p := envPointer(t, database, "envAAA", "tls_key_secret_id"); p.String != sec.ID {
		t.Fatalf("pointer = %q; want %s", p.String, sec.ID)
	}
}

func TestConvertConfigSecretFieldAndResolve(t *testing.T) {
	svc, _ := convertService(t)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	owner := channelOwner("ch1")
	cfg := map[string]string{"host": "smtp.test", "password": "${secret:SMTP_PW}"}

	out, changed, err := svc.ConvertConfigReferenceText(ctx, owner, []string{"password"}, cfg)
	if err != nil || !changed {
		t.Fatalf("ConvertConfigReferenceText = %v, %v; want changed", changed, err)
	}
	if _, has := out["password"]; has || linksIn(t, out)["password"] != sec.ID {
		t.Fatalf("password must become a link to %s, got %v", sec.ID, out)
	}
	if cfg["password"] != "${secret:SMTP_PW}" {
		t.Fatalf("the input map must not be modified")
	}
	resolved, err := svc.ResolveConfigLinks(ctx, owner, out)
	if err != nil || resolved["password"] != "s3cret" || resolved["host"] != "smtp.test" {
		t.Fatalf("ResolveConfigLinks = %v, %v; want the secret's value", resolved, err)
	}
	if _, again, err := svc.ConvertConfigReferenceText(ctx, owner, []string{"password"}, out); err != nil || again {
		t.Fatalf("second conversion changed=%v err=%v; want unchanged", again, err)
	}
}

func TestConvertConfigLeavesNonSecretField(t *testing.T) {
	svc, _ := convertService(t)
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	cfg := map[string]string{"host": "${secret:SMTP_PW}", "password": "plain"}

	out, changed, err := svc.ConvertConfigReferenceText(context.Background(), channelOwner("ch1"), []string{"password"}, cfg)
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v; want nothing converted", changed, err)
	}
	if out["host"] != "${secret:SMTP_PW}" {
		t.Fatalf("a non-secret field keeps its text verbatim, got %q", out["host"])
	}
}

func TestConvertConfigLeavesAmbiguousOrMissing(t *testing.T) {
	svc, _ := convertService(t)
	cfg := map[string]string{"password": "${secret:NOPE}", "token": "a ${secret:NOPE} b"}
	_, changed, err := svc.ConvertConfigReferenceText(context.Background(), channelOwner("ch1"), []string{"password", "token"}, cfg)
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v; want unchanged and no error", changed, err)
	}
}

const metaDDL = `CREATE TABLE IF NOT EXISTS secrets_meta (
    id TEXT PRIMARY KEY, value TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`

func setCutoff(t *testing.T, database *sql.DB, at time.Time) {
	t.Helper()
	stamp := at.UTC().Format(time.RFC3339)
	if _, err := database.Exec(
		"INSERT INTO secrets_meta (id, value, created_at, updated_at) VALUES ('reference_conversion_cutoff', ?, ?, ?)",
		stamp, stamp, stamp); err != nil {
		t.Fatalf("recording cutoff: %v", err)
	}
}

func TestConvertSkipsRowSavedAfterCutoff(t *testing.T) {
	svc, database := convertService(t)
	createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	setCutoff(t, database, time.Now().Add(-time.Hour))
	seedRegistry(t, svc, database, "old", "old", "${secret:REG_PW}")
	seedRegistry(t, svc, database, "late", "late", "${secret:REG_PW}")
	past := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	if _, err := database.Exec("UPDATE registries SET updated_at = ? WHERE id = 'old'", past); err != nil {
		t.Fatal(err)
	}

	n, err := svc.ConvertReferenceText(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want only the row saved before the cutoff", n, err)
	}
	if pointer, _ := registryState(t, database, "late"); pointer.Valid && pointer.String != "" {
		t.Fatalf("a row saved after the cutoff must never be linked at boot, pointer=%q", pointer.String)
	}
	if pointer, _ := registryState(t, database, "old"); pointer.String == "" {
		t.Fatal("the row saved before the cutoff should have converted")
	}
}

func TestConvertColumnsPassRunsOnce(t *testing.T) {
	svc, database := convertService(t)
	ctx := context.Background()
	createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	if n, err := svc.ConvertReferenceText(ctx); err != nil || n != 0 {
		t.Fatalf("first run = %d, %v", n, err)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	seedRegistry(t, svc, database, "reg1", "ghcr", "${secret:REG_PW}")
	if _, err := database.Exec("UPDATE registries SET updated_at = ? WHERE id = 'reg1'", past); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ConvertReferenceText(ctx); err != nil || n != 0 {
		t.Fatalf("a finished conversion must not run again, got %d, %v", n, err)
	}
}

func TestConvertOneBadRowDoesNotStopThePass(t *testing.T) {
	svc, database := convertService(t)
	createSecret(t, svc, "REG_PW", ScopeGlobal, "", "vault-value")
	seedRegistry(t, svc, database, "bad", "bad", "${secret:REG_PW}")
	seedRegistry(t, svc, database, "good", "good", "${secret:REG_PW}")
	if _, err := database.Exec(`CREATE TRIGGER bad_row BEFORE UPDATE ON registries WHEN NEW.id = 'bad'
		BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}

	n, err := svc.ConvertReferenceText(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want the good row converted", n, err)
	}
	if pointer, _ := registryState(t, database, "good"); pointer.String == "" {
		t.Fatal("the row after the failing one was not converted")
	}
	if _, done, err := svc.metaValue(context.Background(), metaColumnsDoneKey); err != nil || done {
		t.Fatalf("a pass with a failed row must stay retryable, done=%v err=%v", done, err)
	}
}

func TestIsReferenceText(t *testing.T) {
	for v, want := range map[string]bool{
		"${secret:PROD_TOKEN}": true, "\t${secret:PROD_TOKEN}\n": true,
		"x${secret:PROD_TOKEN}": false, "${secret:lower}": false, "plain": false, "": false,
		"${secret:A}${secret:B}": false,
	} {
		if got := IsReferenceText(v); got != want {
			t.Errorf("IsReferenceText(%q) = %v; want %v", v, got, want)
		}
	}
	if err := CheckNotReference("password", "${secret:A}"); !errors.Is(err, ErrReferenceText) {
		t.Fatalf("CheckNotReference = %v", err)
	}
}

func TestCutoffCoversStampFormats(t *testing.T) {
	c := ReferenceCutoff{at: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	for stamp, want := range map[string]bool{
		"": true, "garbage": true, "2026-12-16 11:59:59": true, "2026-12-16 12:00:00": true,
		"2026-12-16 12:00:01": false, "2026-12-16T12:00:01Z": false, "2026-12-16T11:00:00Z": true,
	} {
		if got := c.Covers(stamp); got != want {
			t.Errorf("Covers(%q) = %v; want %v", stamp, got, want)
		}
	}
}
