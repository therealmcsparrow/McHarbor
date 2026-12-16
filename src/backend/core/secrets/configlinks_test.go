// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var allowGlobalUse = &useAuthorizer{allowed: map[string]bool{"": true}}

func channelOwner(id string) LinkTarget {
	return LinkTarget{Table: "communication_channels", RowID: id, RowName: "Ops mail " + id}
}

func seedChannel(t *testing.T, svc *Service, database *sql.DB, id string, cfg map[string]string) {
	t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshalling channel config: %v", err)
	}
	ciphertext, err := svc.enc.Encrypt(string(raw))
	if err != nil {
		t.Fatalf("encrypting channel config: %v", err)
	}
	if _, err := database.Exec(
		`INSERT INTO communication_channels (id, name, channel_type, config_enc, created_at, updated_at)
		 VALUES (?, ?, 'smtp', ?, '2026-12-16T00:00:00Z', '2026-12-16T00:00:00Z')`,
		id, "Ops mail "+id, ciphertext,
	); err != nil {
		t.Fatalf("seeding channel: %v", err)
	}
}

func linksIn(t *testing.T, cfg map[string]string) map[string]string {
	t.Helper()
	links, err := ConfigLinksOf(cfg)
	if err != nil {
		t.Fatalf("decoding links: %v", err)
	}
	return links
}

func TestApplyConfigLinksConvertsSecretFieldReference(t *testing.T) {
	svc, _ := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")

	out, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"host": "smtp.test", "password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("ApplyConfigLinks: %v", err)
	}
	if _, ok := out["password"]; ok {
		t.Fatalf("a linked field must not keep its own value: %v", out)
	}
	if out["host"] != "smtp.test" {
		t.Fatalf("other fields must pass through: %v", out)
	}
	if got := linksIn(t, out)["password"]; got != sec.ID {
		t.Fatalf("password link = %q, want %q", got, sec.ID)
	}
	var probe map[string]any
	if err := json.Unmarshal([]byte(out[ConfigLinksKey]), &probe); err != nil {
		t.Fatalf("links must be stored as a JSON-encoded string: %v", err)
	}
}

func TestApplyConfigLinksLeavesNonSecretFieldText(t *testing.T) {
	svc, _ := newTestService(t, allowGlobalUse)
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")

	out, err := svc.ApplyConfigLinks(context.Background(), "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"subject_prefix": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("ApplyConfigLinks: %v", err)
	}
	if out["subject_prefix"] != "${secret:SMTP_PW}" {
		t.Fatalf("a non-secret field must keep its text verbatim: %v", out)
	}
	if _, ok := out[ConfigLinksKey]; ok {
		t.Fatalf("no link may be made for a non-secret field: %v", out)
	}
}

func TestApplyConfigLinksKeepsLinkWhenFieldOmitted(t *testing.T) {
	svc, _ := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	stored, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"host": "smtp.test", "password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}

	for name, incoming := range map[string]map[string]string{
		"omitted":     {"host": "smtp2.test"},
		"empty":       {"host": "smtp2.test", "password": ""},
		"stored copy": {"host": "smtp2.test", ConfigLinksKey: stored[ConfigLinksKey]},
	} {
		out, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"}, incoming, stored)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := linksIn(t, out)["password"]; got != sec.ID {
			t.Fatalf("%s: link lost, links = %v", name, linksIn(t, out))
		}
		if _, ok := out["password"]; ok {
			t.Fatalf("%s: linked field gained a value: %v", name, out)
		}
	}
}

func TestApplyConfigLinksRefusesEnvSecretOnGlobalOwner(t *testing.T) {
	svc, _ := newTestService(t, &useAuthorizer{allowed: map[string]bool{"": true, "envAAA": true}})
	ctx := context.Background()
	envSecret := createSecret(t, svc, "ENV_PW", ScopeEnvironment, "envAAA", "env_value")

	_, err := svc.ApplyConfigLinksWith(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"host": "smtp.test"}, nil, ConfigLinkRequest{Link: map[string]string{"password": envSecret.ID}})
	if !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("explicit link of an environment secret = %v, want ErrLinkScopeDenied", err)
	}

	_, err = svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:ENV_PW}"}, nil)
	if !errors.Is(err, ErrConfigLinkUnresolved) {
		t.Fatalf("${secret:ENV_PW} = %v, want ErrConfigLinkUnresolved (global secrets only)", err)
	}
	if err != nil && (!strings.Contains(err.Error(), "ENV_PW") || !strings.Contains(err.Error(), "password")) {
		t.Fatalf("unresolved error must name the field and the secret: %v", err)
	}
}

func TestApplyConfigLinksRefusalsWriteNothing(t *testing.T) {
	svc, database := newTestService(t, &useAuthorizer{allowed: map[string]bool{"envAAA": true}})
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")

	_, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:SMTP_PW}"}, nil)
	if !errors.Is(err, ErrLinkScopeDenied) {
		t.Fatalf("without global secrets.use = %v, want ErrLinkScopeDenied", err)
	}

	svc.auth = allowGlobalUse
	cases := map[string]struct {
		owner LinkTarget
		req   ConfigLinkRequest
		in    map[string]string
		want  error
	}{
		"not a config owner": {LinkTarget{Table: "registries", RowID: "r1"}, ConfigLinkRequest{Link: map[string]string{"password": sec.ID}}, nil, ErrNotLinkable},
		"not a secret field": {channelOwner("ch1"), ConfigLinkRequest{Link: map[string]string{"host": sec.ID}}, nil, ErrNotLinkable},
		"value and link":     {channelOwner("ch1"), ConfigLinkRequest{Link: map[string]string{"password": sec.ID}}, map[string]string{"password": "typed"}, ErrConfigLinkConflict},
		"link and unlink":    {channelOwner("ch1"), ConfigLinkRequest{Link: map[string]string{"password": sec.ID}, Unlink: []string{"password"}}, nil, ErrConfigLinkConflict},
		"unknown secret":     {channelOwner("ch1"), ConfigLinkRequest{Link: map[string]string{"password": "nope"}}, nil, ErrNotFound},
		"embedded reference": {channelOwner("ch1"), ConfigLinkRequest{}, map[string]string{"password": "pre-${secret:SMTP_PW}"}, ErrConfigLinkUnresolved},
	}
	for name, tc := range cases {
		_, err := svc.ApplyConfigLinksWith(ctx, "user1", tc.owner, []string{"password"}, tc.in, nil, tc.req)
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	if n := referenceCount(t, database, "secret_id = ?", sec.ID); n != 0 {
		t.Fatalf("a refused apply wrote %d references", n)
	}
}

func TestApplyConfigLinksRefusesSystemSecret(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	sec := createSecret(t, svc, "SYS_PW", ScopeGlobal, "", "v")
	if _, err := database.Exec("UPDATE secrets SET system = 1 WHERE id = ?", sec.ID); err != nil {
		t.Fatalf("marking system: %v", err)
	}
	_, err := svc.ApplyConfigLinksWith(context.Background(), "user1", channelOwner("ch1"), []string{"password"},
		nil, nil, ConfigLinkRequest{Link: map[string]string{"password": sec.ID}})
	if !errors.Is(err, ErrLinkSystemSecret) {
		t.Fatalf("err = %v, want ErrLinkSystemSecret", err)
	}
	_, err = svc.ApplyConfigLinks(context.Background(), "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:SYS_PW}"}, nil)
	if !errors.Is(err, ErrConfigLinkUnresolved) {
		t.Fatalf("by name: err = %v, want ErrConfigLinkUnresolved (system secrets are not candidates)", err)
	}
}

func TestApplyConfigLinksOwnValueReplacesLinkAndUnlink(t *testing.T) {
	svc, _ := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	stored, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}

	out, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "typed"}, stored)
	if err != nil {
		t.Fatalf("own value: %v", err)
	}
	if out["password"] != "typed" || len(linksIn(t, out)) != 0 {
		t.Fatalf("a typed value must replace the link: %v", out)
	}

	out, err = svc.ApplyConfigLinksWith(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"host": "h"}, stored, ConfigLinkRequest{Unlink: []string{"password"}})
	if err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if _, ok := out[ConfigLinksKey]; ok {
		t.Fatalf("unlink left the links key: %v", out)
	}
}

// TestApplyConfigLinksLeavesStoredLiteralUnchanged guards an unrelated save of a
// row whose secret field still holds a legacy ${secret:NAME}: the merged config
// carries it unchanged, and that must neither need secrets.use nor create a link.
func TestApplyConfigLinksLeavesStoredLiteralUnchanged(t *testing.T) {
	svc, _ := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	stored := map[string]string{"host": "h", "password": "${secret:SMTP_PW}"}

	for name, authz := range map[string]Authorizer{
		"without secrets.use": &useAuthorizer{allowed: map[string]bool{}},
		"with secrets.use":    allowGlobalUse,
	} {
		svc.auth = authz
		incoming := map[string]string{"host": "h2", "password": "${secret:SMTP_PW}"}
		out, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"}, incoming, stored)
		if err != nil {
			t.Fatalf("%s: an unrelated save failed: %v", name, err)
		}
		if out["password"] != "${secret:SMTP_PW}" || len(linksIn(t, out)) != 0 {
			t.Fatalf("%s: a stored literal was converted: %v", name, out)
		}
	}
}

func TestApplyConfigLinksChecksUseBeforeNameLookup(t *testing.T) {
	svc, _ := newTestService(t, &useAuthorizer{allowed: map[string]bool{}})
	ctx := context.Background()
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")

	for _, name := range []string{"SMTP_PW", "DOES_NOT_EXIST"} {
		_, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
			map[string]string{"password": "${secret:" + name + "}"}, nil)
		if !errors.Is(err, ErrLinkScopeDenied) {
			t.Fatalf("%s without secrets.use = %v, want ErrLinkScopeDenied whether or not it exists", name, err)
		}
	}

	svc.auth = allowGlobalUse
	_, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:DOES_NOT_EXIST}"}, nil)
	if !errors.Is(err, ErrConfigLinkUnresolved) || strings.Contains(err.Error(), "matches") {
		t.Fatalf("unresolved = %v, want one generic message without a match count", err)
	}
}

func TestResolveConfigLinksRefusesSystemOrScopedSecret(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sys := createSecret(t, svc, "SYS_PW", ScopeGlobal, "", "system-value")
	if _, err := database.Exec("UPDATE secrets SET system = 1 WHERE id = ?", sys.ID); err != nil {
		t.Fatal(err)
	}
	env := createSecret(t, svc, "ENV_PW", ScopeEnvironment, "envAAA", "env-value")

	for id, want := range map[string]error{sys.ID: ErrLinkSystemSecret, env.ID: ErrLinkScopeDenied} {
		crafted := map[string]string{ConfigLinksKey: `{"password":"` + id + `"}`}
		out, err := svc.ResolveConfigLinks(ctx, channelOwner("ch1"), crafted)
		if !errors.Is(err, want) || out != nil {
			t.Fatalf("crafted link to %s = %v, %v; want %v and nothing resolved", id, out, err, want)
		}
	}
}

func TestResolveConfigLinksStripsReservedKey(t *testing.T) {
	svc, _ := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	stored, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"host": "smtp.test", "password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}

	resolved, err := svc.ResolveConfigLinks(ctx, channelOwner("ch1"), stored)
	if err != nil {
		t.Fatalf("ResolveConfigLinks: %v", err)
	}
	if resolved["password"] != "s3cret" || resolved["host"] != "smtp.test" {
		t.Fatalf("resolved = %v", resolved)
	}
	if _, ok := resolved[ConfigLinksKey]; ok {
		t.Fatalf("the reserved key must never reach a plugin: %v", resolved)
	}
	if _, ok := stored[ConfigLinksKey]; !ok {
		t.Fatal("ResolveConfigLinks must not mutate its input")
	}
}

func TestResolveConfigLinksMissingIsLoud(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	stored, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}
	if _, err := database.Exec("DELETE FROM secrets WHERE id = ?", sec.ID); err != nil {
		t.Fatalf("deleting secret: %v", err)
	}

	_, err = svc.ResolveConfigLinks(ctx, channelOwner("ch1"), stored)
	if !errors.Is(err, ErrLinkedSecretMissing) {
		t.Fatalf("err = %v, want ErrLinkedSecretMissing", err)
	}
	for _, want := range []string{sec.ID, "Ops mail ch1", "password"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q must name %q", err, want)
		}
	}
}

func TestConfigLinkInfoReportsLinkNotValue(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	gone := createSecret(t, svc, "OLD_TOKEN", ScopeGlobal, "", "t0ken")
	stored, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password", "token"},
		map[string]string{"password": "${secret:SMTP_PW}", "token": "${secret:OLD_TOKEN}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}
	if _, err := database.Exec("DELETE FROM secrets WHERE id = ?", gone.ID); err != nil {
		t.Fatalf("deleting secret: %v", err)
	}

	info, err := svc.ConfigLinkInfo(ctx, stored)
	if err != nil {
		t.Fatalf("ConfigLinkInfo: %v", err)
	}
	if got := info["password"]; got.SecretID != sec.ID || got.Name != "SMTP_PW" || got.Version != 1 || got.Missing {
		t.Fatalf("password view = %+v", got)
	}
	if got := info["token"]; got.SecretID != gone.ID || !got.Missing {
		t.Fatalf("broken link view = %+v, want missing", got)
	}
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("marshalling: %v", err)
	}
	if strings.Contains(string(raw), "s3cret") {
		t.Fatalf("a link view carried the value: %s", raw)
	}
}

func TestSyncConfigLinkReferencesTracksLinks(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	other := createSecret(t, svc, "SMTP_PW2", ScopeGlobal, "", "other")
	seedChannel(t, svc, database, "ch1", map[string]string{"host": "h"})

	linked, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}
	changes, err := svc.SyncConfigLinkReferences(ctx, database, channelOwner("ch1"), nil, linked)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if len(changes) != 1 || changes[0].Field != "password" || changes[0].LinkedSecretID != sec.ID || changes[0].UnlinkedSecretID != "" {
		t.Fatalf("changes = %+v", changes)
	}
	where := "secret_id = ? AND resource_type = 'link:communication_channels' AND resource_id = 'ch1' AND field = 'password'"
	if n := referenceCount(t, database, where, sec.ID); n != 1 {
		t.Fatalf("link reference rows = %d, want 1", n)
	}

	// The orphan sweep probes the catalogue's communication_channels row; it exists.
	if _, err := svc.PruneOrphanedLinkReferences(ctx); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if n := referenceCount(t, database, where, sec.ID); n != 1 {
		t.Fatal("the prune removed a config link whose channel still exists")
	}
	if err := svc.Delete(ctx, sec.ID, true); !errors.Is(err, ErrLinkedInUse) {
		t.Fatalf("deleting a config-linked secret = %v, want ErrLinkedInUse even with force", err)
	}

	relinked, err := svc.ApplyConfigLinksWith(ctx, "user1", channelOwner("ch1"), []string{"password"},
		nil, linked, ConfigLinkRequest{Link: map[string]string{"password": other.ID}})
	if err != nil {
		t.Fatalf("relinking: %v", err)
	}
	changes, err = svc.SyncConfigLinkReferences(ctx, database, channelOwner("ch1"), linked, relinked)
	if err != nil {
		t.Fatalf("sync relink: %v", err)
	}
	if len(changes) != 1 || changes[0].LinkedSecretID != other.ID || changes[0].UnlinkedSecretID != sec.ID {
		t.Fatalf("relink changes = %+v", changes)
	}
	if n := referenceCount(t, database, where, sec.ID); n != 0 {
		t.Fatal("the replaced link kept its reference")
	}

	if _, err := svc.SyncConfigLinkReferences(ctx, database, channelOwner("ch1"), relinked, nil); err != nil {
		t.Fatalf("sync delete: %v", err)
	}
	if n := referenceCount(t, database, "resource_id = 'ch1'"); n != 0 {
		t.Fatalf("references left after removing every link: %d", n)
	}
}

func TestConfigLinkPruneDropsReferenceOfDeletedChannel(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	sec := createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	seedChannel(t, svc, database, "ch1", map[string]string{})
	linked, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}
	if _, err := svc.SyncConfigLinkReferences(ctx, database, channelOwner("ch1"), nil, linked); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if _, err := database.Exec("DELETE FROM communication_channels WHERE id = 'ch1'"); err != nil {
		t.Fatalf("deleting channel: %v", err)
	}
	removed, err := svc.PruneOrphanedLinkReferences(ctx)
	if err != nil || removed != 1 {
		t.Fatalf("prune = %d, %v; want 1 removed", removed, err)
	}
	if n := referenceCount(t, database, "secret_id = ?", sec.ID); n != 0 {
		t.Fatalf("orphaned config link kept: %d", n)
	}
}

// TestConfigLinksSurviveAdoptedCopy guards the KindJSON adoption of the whole
// channel config: the vault copy must carry the links map byte for byte.
func TestConfigLinksSurviveAdoptedCopy(t *testing.T) {
	svc, database := newTestService(t, allowGlobalUse)
	ctx := context.Background()
	createSecret(t, svc, "SMTP_PW", ScopeGlobal, "", "s3cret")
	linked, err := svc.ApplyConfigLinks(ctx, "user1", channelOwner("ch1"), []string{"password"},
		map[string]string{"host": "smtp.test", "password": "${secret:SMTP_PW}"}, nil)
	if err != nil {
		t.Fatalf("linking: %v", err)
	}
	seedChannel(t, svc, database, "ch1", linked)

	var spec LegacyColumn
	for _, c := range LegacyCatalog() {
		if c.Table == "communication_channels" {
			spec = c
		}
	}
	if err := svc.AdoptLegacyColumns(ctx, spec); err != nil {
		t.Fatalf("adopting: %v", err)
	}
	var pointer sql.NullString
	var legacy string
	if err := database.QueryRow(
		"SELECT config_secret_id, config_enc FROM communication_channels WHERE id = 'ch1'",
	).Scan(&pointer, &legacy); err != nil {
		t.Fatalf("reading channel: %v", err)
	}
	if pointer.String == "" {
		t.Fatal("the channel config was not adopted")
	}
	raw, err := svc.ReadThrough(ctx, pointer, legacy)
	if err != nil {
		t.Fatalf("ReadThrough: %v", err)
	}
	cfg := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("decoding adopted copy: %v", err)
	}
	if cfg[ConfigLinksKey] != linked[ConfigLinksKey] {
		t.Fatalf("adopted copy links = %q, want %q", cfg[ConfigLinksKey], linked[ConfigLinksKey])
	}
	resolved, err := svc.ResolveConfigLinks(ctx, channelOwner("ch1"), cfg)
	if err != nil || resolved["password"] != "s3cret" {
		t.Fatalf("resolving the adopted copy = %v, %v", resolved, err)
	}
}
