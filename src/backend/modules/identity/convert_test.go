// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// legacyDirectory creates a directory provider and then overwrites its stored
// config with cfg, as an older save that kept `${secret:NAME}` as text would have.
func legacyDirectory(t *testing.T, f *linkFixture, svc *Service, cfg map[string]string) *Provider {
	t.Helper()
	mustExec(t, svc.db, `CREATE TABLE IF NOT EXISTS secrets_meta (
		id TEXT PRIMARY KEY, value TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`)
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
		Config: map[string]string{"host": "ldap.test"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	encoded, err := svc.encodeConfig("ldap", cfg)
	if err != nil {
		t.Fatalf("encoding legacy config: %v", err)
	}
	mustExec(t, svc.db, "UPDATE identity_providers SET config = ? WHERE id = ?", encoded, p.ID)
	return p
}

func TestConvertConfigIdentitySecretField(t *testing.T) {
	f, svc := ldapFixture(t)
	p := legacyDirectory(t, f, svc, map[string]string{
		"host": "ldap.test", "bind_password": "${secret:IDP_SECRET}", "api_token": "keep-me",
		"client_secret": "${secret:IDP_SECRET}",
	})

	n, err := svc.ConvertReferenceText(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 1", n, err)
	}
	stored := f.storedConfig(t, p.ID)
	if _, has := stored["bind_password"]; has || !strings.Contains(stored[coresecrets.ConfigLinksKey], f.secret.ID) {
		t.Fatalf("bind_password must become a link, stored=%v", stored)
	}
	if stored["client_secret"] == "" {
		t.Fatal("client_secret is owned by the column logic and must not be linked here")
	}
	got, err := f.sentConfig(t, p.ID)
	if err != nil || got["bind_password"] != "v1" || got["api_token"] != "keep-me" || got["host"] != "ldap.test" {
		t.Fatalf("plugin config = %v %v; want the vault value and the untouched fields", got, err)
	}
	if f.refCount(t, f.secret.ID) != 1 {
		t.Fatalf("link references = %d; want 1", f.refCount(t, f.secret.ID))
	}
	if again, err := svc.ConvertReferenceText(f.ctx); err != nil || again != 0 {
		t.Fatalf("second run = %d, %v; want 0", again, err)
	}
}

func TestConvertConfigLeavesNonSecretField(t *testing.T) {
	f, svc := ldapFixture(t)
	p := legacyDirectory(t, f, svc, map[string]string{"host": "${secret:IDP_SECRET}"})

	n, err := svc.ConvertReferenceText(f.ctx)
	if err != nil || n != 0 {
		t.Fatalf("ConvertReferenceText = %d, %v; want 0", n, err)
	}
	if got := f.storedConfig(t, p.ID)["host"]; got != "${secret:IDP_SECRET}" {
		t.Fatalf("a non-secret field keeps its text verbatim, got %q", got)
	}
}

func TestConvertConfigSkipsRowSavedAfterCutoff(t *testing.T) {
	f, svc := ldapFixture(t)
	p := legacyDirectory(t, f, svc, map[string]string{"bind_password": "${secret:IDP_SECRET}"})
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	mustExec(t, svc.db, "UPDATE identity_providers SET updated_at = ? WHERE id = ?", later, p.ID)

	if n, err := svc.ConvertReferenceText(f.ctx); err != nil || n != 0 {
		t.Fatalf("ConvertReferenceText = %d, %v; a row saved after the cutoff must not convert", n, err)
	}
	if got := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]; got != "" {
		t.Fatalf("a provider saved after the cutoff was linked: %q", got)
	}
}

func TestConvertConfigOneBadRowDoesNotStopThePass(t *testing.T) {
	f, svc := ldapFixture(t)
	bad := legacyDirectory(t, f, svc, map[string]string{
		"bind_password": "${secret:IDP_SECRET}", coresecrets.ConfigLinksKey: "{not json",
	})
	good := legacyDirectory(t, f, svc, map[string]string{"bind_password": "${secret:IDP_SECRET}"})

	n, err := svc.ConvertReferenceText(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("ConvertReferenceText = %d, %v; want the good provider converted", n, err)
	}
	if got := f.storedConfig(t, good.ID)[coresecrets.ConfigLinksKey]; got == "" {
		t.Fatal("the provider after the malformed one was not converted")
	}
	if got := f.storedConfig(t, bad.ID)[coresecrets.ConfigLinksKey]; got != "{not json" {
		t.Fatalf("the malformed row must be left as is, got %q", got)
	}
}

func TestConvertConfigSkipsUnloadedPlugin(t *testing.T) {
	f, svc := ldapFixture(t)
	loaded := svc.lookupAdapter
	p := legacyDirectory(t, f, svc, map[string]string{"bind_password": "${secret:IDP_SECRET}"})

	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return nil, plugin.IdentityAdapterSpec{}, false
	}
	if n, err := svc.ConvertReferenceText(f.ctx); err != nil || n != 0 {
		t.Fatalf("with the plugin unloaded = %d, %v; want 0", n, err)
	}
	svc.lookupAdapter = loaded
	if got := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]; got != "" {
		t.Fatalf("nothing may be linked while the plugin is unloaded, got %q", got)
	}
	if n, err := svc.ConvertReferenceText(f.ctx); err != nil || n != 1 {
		t.Fatalf("on the next boot = %d, %v; want 1", n, err)
	}
}
