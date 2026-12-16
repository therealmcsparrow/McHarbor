// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"testing"
	"time"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func (f *channelFixture) seedLegacyChannel(t *testing.T, id string, cfg map[string]string) {
	t.Helper()
	if _, err := f.db.Exec(`CREATE TABLE IF NOT EXISTS secrets_meta (
		id TEXT PRIMARY KEY, value TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	configEnc, err := f.svc.encryptConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(
		`INSERT INTO communication_channels (id, name, channel_type, method, is_default, enabled, config_enc, created_at, updated_at)
		 VALUES (?, 'Legacy', 'mailer', '', 0, 1, ?, '2026-12-16T00:00:00Z', '2026-12-16T00:00:00Z')`, id, configEnc,
	); err != nil {
		t.Fatal(err)
	}
}

func TestConvertConfigChannelSecretField(t *testing.T) {
	f := newChannelFixture(t)
	f.seedLegacyChannel(t, "legacy1", map[string]string{"host": "mail.invalid", "password": "${secret:SMTP_PW}"})

	n, err := f.svc.ConvertReferenceText(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 1", n, err)
	}
	stored := f.storedConfig(t, "legacy1")
	if _, has := stored["password"]; has {
		t.Fatalf("a converted field keeps no own value: %v", stored)
	}
	if f.linkRefs(t, "legacy1") != 1 {
		t.Fatal("conversion wrote no link reference row")
	}
	if _, err := f.svc.TestChannel(f.ctx, "legacy1"); err != nil {
		t.Fatalf("TestChannel: %v", err)
	}
	if f.client.last["password"] != "vault-v1" {
		t.Fatalf("transport got %q; want the vault value", f.client.last["password"])
	}
	if again, err := f.svc.ConvertReferenceText(f.ctx); err != nil || again != 0 {
		t.Fatalf("second run = %d, %v; want 0", again, err)
	}
}

func TestConvertConfigLeavesNonSecretField(t *testing.T) {
	f := newChannelFixture(t)
	f.seedLegacyChannel(t, "legacy1", map[string]string{"host": "${secret:SMTP_PW}", "password": "plain"})

	n, err := f.svc.ConvertReferenceText(f.ctx)
	if err != nil || n != 0 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 0", n, err)
	}
	if got := f.storedConfig(t, "legacy1")["host"]; got != "${secret:SMTP_PW}" {
		t.Fatalf("a non-secret field keeps its text verbatim, got %q", got)
	}
	if f.linkRefs(t, "legacy1") != 0 {
		t.Fatal("no link may be recorded")
	}
}

func TestConvertConfigSkipsRowSavedAfterCutoff(t *testing.T) {
	f := newChannelFixture(t)
	f.seedLegacyChannel(t, "late1", map[string]string{"password": "${secret:SMTP_PW}"})
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if _, err := f.db.Exec("UPDATE communication_channels SET updated_at = ? WHERE id = 'late1'", later); err != nil {
		t.Fatal(err)
	}

	if n, err := f.svc.ConvertReferenceText(f.ctx); err != nil || n != 0 {
		t.Fatalf("ConvertReferenceText = %d, %v; a channel saved after the cutoff must not convert", n, err)
	}
	if got := f.storedConfig(t, "late1")["password"]; got != "${secret:SMTP_PW}" {
		t.Fatalf("a channel saved after the cutoff was changed: %q", got)
	}
}

func TestConvertConfigOneBadRowDoesNotStopThePass(t *testing.T) {
	f := newChannelFixture(t)
	f.seedLegacyChannel(t, "bad1", map[string]string{
		"password": "${secret:SMTP_PW}", coresecrets.ConfigLinksKey: "{not json",
	})
	f.seedLegacyChannel(t, "good1", map[string]string{"password": "${secret:SMTP_PW}"})

	n, err := f.svc.ConvertReferenceText(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want the good channel converted", n, err)
	}
	if f.linkRefs(t, "good1") != 1 {
		t.Fatal("the channel after the malformed one was not converted")
	}
}

func TestConvertConfigSkipsUnloadedPlugin(t *testing.T) {
	f := newChannelFixture(t)
	f.seedLegacyChannel(t, "legacy1", map[string]string{"password": "${secret:SMTP_PW}"})

	f.svc.SetPluginRuntime(nil)
	if n, err := f.svc.ConvertReferenceText(f.ctx); err != nil || n != 0 {
		t.Fatalf("with the plugin unloaded = %d, %v; want 0", n, err)
	}
	if got := f.storedConfig(t, "legacy1")["password"]; got != "${secret:SMTP_PW}" {
		t.Fatalf("an unloaded plugin's row must stay as is, got %q", got)
	}

	f.svc.SetPluginRuntime(recordingSource{client: f.client})
	if n, err := f.svc.ConvertReferenceText(f.ctx); err != nil || n != 1 {
		t.Fatalf("on the next boot = %d, %v; want 1", n, err)
	}
}
