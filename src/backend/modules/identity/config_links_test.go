// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/types"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// denyUse is an authorizer that refuses every permission, so a save that needs
// secrets.use fails and one that does not still goes through.
type denyUse struct{}

func (denyUse) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return false, nil
}

// ldapFixture is the link fixture with a directory-style adapter: a bind password
// declared by Type, an API token declared by the Secret flag, and plain fields.
func ldapFixture(t *testing.T) (*linkFixture, *Service) {
	t.Helper()
	f, svc := newLinkFixture(t)
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return f.client, plugin.IdentityAdapterSpec{
			ProviderType: "ldap",
			ConfigSchema: []types.ConfigFieldDecl{
				{Key: "client_secret", Type: "secret"},
				{Key: "host", Type: "string"},
				{Key: "bind_password", Type: "secret"},
				{Key: "api_token", Type: "string", Secret: true},
			},
		}, true
	}
	return f, svc
}

func (f *linkFixture) newSecret(t *testing.T, name, value string) *coresecrets.Secret {
	t.Helper()
	sec, _, err := f.vault.Create(f.ctx, "user1", "", coresecrets.CreateRequest{
		Name: name, Scope: coresecrets.ScopeGlobal, Value: value,
	})
	if err != nil {
		t.Fatalf("creating secret %s: %v", name, err)
	}
	return sec
}

// ldapProvider creates a directory provider whose bind password links to secret.
func (f *linkFixture) ldapProvider(t *testing.T, secretID string) *Provider {
	t.Helper()
	p, err := f.svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
		Config:      map[string]string{"host": "ldap.test"},
		ConfigLinks: map[string]string{"bind_password": secretID},
	})
	if err != nil {
		t.Fatalf("creating linked directory provider: %v", err)
	}
	return p
}

// sentConfig is the whole config map a plugin would be handed for the provider.
func (f *linkFixture) sentConfig(t *testing.T, id string) (map[string]string, error) {
	t.Helper()
	provider, err := f.svc.loadRuntimeProvider(f.ctx, id)
	if err != nil {
		t.Fatalf("loading provider: %v", err)
	}
	return f.svc.providerToConfigMap(f.ctx, provider)
}

func (f *linkFixture) refCount(t *testing.T, secretID string) int {
	t.Helper()
	refs, err := f.vault.LinkReferences(f.ctx, secretID)
	if err != nil {
		t.Fatalf("link references: %v", err)
	}
	return len(refs)
}

func TestIdentityLinkedConfigReachesPlugin(t *testing.T) {
	f, svc := ldapFixture(t)
	tokenSecret := f.newSecret(t, "IDP_TOKEN", "t1")
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
		Config:      map[string]string{"host": "ldap.test"},
		ConfigLinks: map[string]string{"bind_password": f.secret.ID, "api_token": tokenSecret.ID},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	stored := f.storedConfig(t, p.ID)
	if _, kept := stored["bind_password"]; kept {
		t.Fatalf("stored config kept the linked field's value: %v", stored)
	}
	if strings.Contains(stored[coresecrets.ConfigLinksKey], "enc:v1:") || !strings.Contains(stored[coresecrets.ConfigLinksKey], f.secret.ID) {
		t.Fatalf("links must be stored as plain JSON, got %q", stored[coresecrets.ConfigLinksKey])
	}

	got, err := f.sentConfig(t, p.ID)
	if err != nil || got["bind_password"] != "v1" || got["api_token"] != "t1" || got["host"] != "ldap.test" {
		t.Fatalf("plugin config = %v %v, want the vault values", got, err)
	}
	if _, leaked := got[coresecrets.ConfigLinksKey]; leaked {
		t.Fatal("the reserved links key reached the plugin")
	}
	if got["client_secret"] != "own-client" {
		t.Fatalf("client_secret = %q, the column logic must be undisturbed", got["client_secret"])
	}

	if _, _, err := f.vault.Rotate(f.ctx, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "v2"}); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	mustExec(t, svc.db, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID)
	if _, err := svc.BeginAuth(f.ctx, p.ID, "https://mcharbor.test"); err != nil {
		t.Fatalf("BeginAuth: %v", err)
	}
	if f.client.got["bind_password"] != "v2" {
		t.Fatalf("BeginAuth handed the plugin bind_password %q, want v2", f.client.got["bind_password"])
	}
	if _, leaked := f.client.got[coresecrets.ConfigLinksKey]; leaked {
		t.Fatal("BeginAuth handed the plugin the reserved links key")
	}

	host := NewHostProvisioner(svc.db, svc.encryption, nil)
	mustExec(t, svc.db, "UPDATE identity_providers SET provider_type = 'ldap' WHERE id = ?", p.ID)
	hostCfg, err := host.ExternalProviderConfig(f.ctx, p.ID, "ldap")
	if err != nil || hostCfg["bind_password"] != "v2" {
		t.Fatalf("host config = %v %v, want the rotated vault value", hostCfg, err)
	}
	if _, leaked := hostCfg[coresecrets.ConfigLinksKey]; leaked {
		t.Fatal("the host path leaked the reserved links key")
	}
}

func TestIdentityRedactedConfigShowsLink(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)

	got, err := svc.ByID(f.ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	view, ok := got.ConfigLinks["bind_password"]
	if !ok || view.SecretID != f.secret.ID || view.Name != "IDP_SECRET" || view.Missing {
		t.Fatalf("configLinks = %+v, want bind_password -> IDP_SECRET", got.ConfigLinks)
	}
	list, err := svc.List(f.ctx)
	if err != nil || len(list) != 1 || list[0].ConfigLinks["bind_password"].SecretID != f.secret.ID {
		t.Fatalf("list = %+v %v", list, err)
	}
	for _, v := range []any{p, got, list} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if strings.Contains(s, `"v1"`) || strings.Contains(s, coresecrets.ConfigLinksKey) || strings.Contains(s, "bind_password\":\"") {
			t.Fatalf("response leaks a value or the reserved key: %s", s)
		}
		if !strings.Contains(s, `"configLinks":{"bind_password":{"secretId":"`+f.secret.ID) {
			t.Fatalf("response lacks configLinks: %s", s)
		}
	}
	if _, has := got.Config[coresecrets.ConfigLinksKey]; has {
		t.Fatalf("redacted config carries the reserved key: %v", got.Config)
	}
	if redacted := redactConfigValues(map[string]string{coresecrets.ConfigLinksKey: `{"a":"b"}`, "host": "h"}); len(redacted) != 1 {
		t.Fatalf("redactConfigValues = %v, want only host", redacted)
	}
}

func TestIdentityMissingConfigLinkedSecretFailsLoudly(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	mustExec(t, svc.db, "PRAGMA foreign_keys = OFF")
	mustExec(t, svc.db, "DELETE FROM secrets WHERE id = ?", f.secret.ID)

	cfg, err := f.sentConfig(t, p.ID)
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), f.secret.ID) {
		t.Fatalf("config = %v err = %v, want ErrLinkedSecretMissing naming %s", cfg, err, f.secret.ID)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrIdentityLinkedSecretMissing || status != http.StatusConflict {
		t.Fatalf("mapped to %v %v %v", code, status, ok)
	}

	mustExec(t, svc.db, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID)
	if _, err := svc.BeginAuth(f.ctx, p.ID, "https://mcharbor.test"); !errors.Is(err, coresecrets.ErrLinkedSecretMissing) {
		t.Fatalf("BeginAuth err = %v, want ErrLinkedSecretMissing (never an empty bind password)", err)
	}
	host := NewHostProvisioner(svc.db, svc.encryption, nil)
	mustExec(t, svc.db, "UPDATE identity_providers SET provider_type = 'ldap' WHERE id = ?", p.ID)
	if _, err := host.ExternalProviderConfig(f.ctx, p.ID, "ldap"); !errors.Is(err, coresecrets.ErrLinkedSecretMissing) {
		t.Fatalf("host path err = %v, want ErrLinkedSecretMissing", err)
	}

	result, err := svc.TestConnectionSteps(f.ctx, p.ID)
	if err != nil {
		t.Fatalf("TestConnectionSteps: %v", err)
	}
	var detail string
	for _, step := range result.Steps {
		if step.Name == "configuration" {
			detail = step.Detail
		}
	}
	if !strings.Contains(detail, f.secret.ID) {
		t.Fatalf("configuration step detail = %q, want it to name %s", detail, f.secret.ID)
	}
	got, err := svc.ByID(f.ctx, p.ID)
	if err != nil || !got.ConfigLinks["bind_password"].Missing {
		t.Fatalf("view of a broken link = %+v %v, want missing", got.ConfigLinks, err)
	}
}

func TestIdentityConfigSaveWithoutFieldKeepsLink(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	before := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]

	name := "renamed"
	for _, in := range []UpdateProviderInput{
		{Name: &name},
		{Config: map[string]string{"host": "other.test"}},
		{Config: map[string]string{"host": "other.test", "bind_password": ""}},
	} {
		if _, change, err := svc.Update(f.ctx, "user1", p.ID, in); err != nil || len(change.Config) != 0 {
			t.Fatalf("update %+v: change %+v err %v", in, change, err)
		}
		if got := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]; got != before {
			t.Fatalf("links = %q after %+v, want %q", got, in, before)
		}
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["bind_password"] != "v1" || got["host"] != "other.test" {
		t.Fatalf("plugin config = %v %v", got, err)
	}
	if n := f.refCount(t, f.secret.ID); n != 1 {
		t.Fatalf("link references = %d, want 1", n)
	}
}

func TestIdentityConfigOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)

	_, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Config: map[string]string{"bind_password": "own-bind"}})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(change.Config) != 1 || change.Config[0].Field != "bind_password" || change.Config[0].UnlinkedSecretID != f.secret.ID || change.Config[0].LinkedSecretID != "" {
		t.Fatalf("change = %+v, want the implicit unlink of %s", change.Config, f.secret.ID)
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["bind_password"] != "own-bind" {
		t.Fatalf("plugin config = %v %v, want the own value", got, err)
	}
	now, err := f.vault.ByID(f.ctx, f.secret.ID)
	if err != nil || now.Version != f.secret.Version {
		t.Fatalf("secret version = %v (%v), want unchanged %d", now, err, f.secret.Version)
	}
	if n := f.refCount(t, f.secret.ID); n != 0 {
		t.Fatalf("link references = %d, want none", n)
	}
	if _, has := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]; has {
		t.Fatal("an empty link map must not leave the reserved key behind")
	}
	if stored := f.storedConfig(t, p.ID)["bind_password"]; !strings.HasPrefix(stored, encPrefix) {
		t.Fatalf("own bind password stored as %q, want it encrypted", stored)
	}
}

func TestIdentityConfigRefusalsWriteNothing(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	other := f.newSecret(t, "IDP_OTHER", "o1")
	before := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]

	cases := map[string]struct {
		in   UpdateProviderInput
		want error
	}{
		"client_secret link":   {UpdateProviderInput{ConfigLinks: map[string]string{"client_secret": other.ID}}, coresecrets.ErrNotLinkable},
		"client_secret unlink": {UpdateProviderInput{ConfigUnlinks: []string{"client_secret"}}, coresecrets.ErrNotLinkable},
		"reserved name":        {UpdateProviderInput{ConfigLinks: map[string]string{"__vault_links": other.ID}}, coresecrets.ErrNotLinkable},
		"reserved config key":  {UpdateProviderInput{Config: map[string]string{"__vault_links": `{"bind_password":"x"}`}}, coresecrets.ErrNotLinkable},
		"non-secret field":     {UpdateProviderInput{ConfigLinks: map[string]string{"host": other.ID}}, coresecrets.ErrNotLinkable},
		"value and link": {UpdateProviderInput{
			Config: map[string]string{"api_token": "typed"}, ConfigLinks: map[string]string{"api_token": other.ID}}, coresecrets.ErrConfigLinkConflict},
		"link and unlink": {UpdateProviderInput{
			ConfigLinks: map[string]string{"bind_password": other.ID}, ConfigUnlinks: []string{"bind_password"}}, coresecrets.ErrConfigLinkConflict},
		"unknown secret": {UpdateProviderInput{ConfigLinks: map[string]string{"api_token": "nope"}}, coresecrets.ErrNotFound},
		"own value beside a refused link": {UpdateProviderInput{
			Config:      map[string]string{"bind_password": "own"},
			ConfigLinks: map[string]string{"api_token": "nope"}}, coresecrets.ErrNotFound},
	}
	for name, tc := range cases {
		if _, _, err := svc.Update(f.ctx, "user1", p.ID, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
		if got := f.storedConfig(t, p.ID)[coresecrets.ConfigLinksKey]; got != before {
			t.Errorf("%s: a refused save changed the links to %q", name, got)
		}
	}
	if n := f.refCount(t, f.secret.ID); n != 1 {
		t.Fatalf("link references = %d after refusals, want the one kept", n)
	}

	_, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "both", ProviderType: "ldap", Config: map[string]string{"bind_password": "typed"},
		ConfigLinks: map[string]string{"bind_password": other.ID},
	})
	if !errors.Is(err, coresecrets.ErrConfigLinkConflict) {
		t.Fatalf("create with value and link: err = %v", err)
	}
	_, err = svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "bad", ProviderType: "ldap", ConfigLinks: map[string]string{"bind_password": "nope"},
	})
	if !errors.Is(err, coresecrets.ErrNotFound) {
		t.Fatalf("create with unknown secret: err = %v", err)
	}
	var rows int
	if err := svc.db.QueryRowContext(f.ctx, "SELECT COUNT(*) FROM identity_providers").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d %v, want only the original provider", rows, err)
	}
}

func TestIdentityConfigLinkMapsCodes(t *testing.T) {
	cases := []struct {
		err    error
		code   string
		status int
	}{
		{coresecrets.ErrConfigLinkConflict, string(ErrIdentityLinkAndValue), http.StatusBadRequest},
		{coresecrets.ErrConfigLinkUnresolved, string(ErrIdentityLinkUnresolved), http.StatusBadRequest},
		{coresecrets.ErrNotLinkable, string(ErrIdentityLinkInvalid), http.StatusBadRequest},
		{coresecrets.ErrLinkScopeDenied, string(ErrIdentityLinkScopeDenied), http.StatusForbidden},
	}
	for _, tc := range cases {
		code, status, ok := linkErrorStatus(tc.err)
		if !ok || string(code) != tc.code || status != tc.status {
			t.Errorf("%v mapped to %v %v %v, want %s %d", tc.err, code, status, ok, tc.code, tc.status)
		}
	}
}

func TestIdentityConfigUnlinkAndRelinkReportChanges(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	other := f.newSecret(t, "IDP_OTHER", "o1")

	_, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ConfigLinks: map[string]string{"bind_password": other.ID}})
	if err != nil || len(change.Config) != 1 || change.Config[0].LinkedSecretID != other.ID || change.Config[0].UnlinkedSecretID != f.secret.ID {
		t.Fatalf("relink: change %+v err %v", change.Config, err)
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["bind_password"] != "o1" {
		t.Fatalf("plugin config = %v %v, want o1", got, err)
	}
	if f.refCount(t, f.secret.ID) != 0 || f.refCount(t, other.ID) != 1 {
		t.Fatal("references did not follow the relink")
	}

	_, change, err = svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ConfigUnlinks: []string{"bind_password"}})
	if err != nil || len(change.Config) != 1 || change.Config[0].UnlinkedSecretID != other.ID || change.Config[0].LinkedSecretID != "" {
		t.Fatalf("unlink: change %+v err %v", change.Config, err)
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["bind_password"] != "" {
		t.Fatalf("plugin config = %v %v, want an empty bind password after an explicit unlink", got, err)
	}
	if _, err := f.vault.ByID(f.ctx, other.ID); err != nil {
		t.Fatalf("the secret itself must survive an unlink: %v", err)
	}
	if f.refCount(t, other.ID) != 0 {
		t.Fatal("unlink left its reference row")
	}
}

func TestIdentityConfigReferenceConvertsOnlyWhenTyped(t *testing.T) {
	f, svc := ldapFixture(t)
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
		Config: map[string]string{"host": "ldap.test", "bind_password": "${secret:IDP_SECRET}"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, has := f.storedConfig(t, p.ID)["bind_password"]; has {
		t.Fatal("a typed ${secret:NAME} was stored as text instead of a link")
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["bind_password"] != "v1" {
		t.Fatalf("plugin config = %v %v, want the resolved vault value", got, err)
	}

	// A legacy literal already stored in a secret field is not reconverted by an
	// unrelated save, and that save needs no secrets.use.
	legacy, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "legacy", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
		Config: map[string]string{"host": "ldap.test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	enc, err := svc.encodeConfig("ldap", map[string]string{"host": "ldap.test", "bind_password": "${secret:IDP_SECRET}"})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, svc.db, "UPDATE identity_providers SET config = ? WHERE id = ?", enc, legacy.ID)
	before := f.storedConfig(t, legacy.ID)["bind_password"]
	refsBefore := f.refCount(t, f.secret.ID)

	svc.WithAuthorizer(denyUse{})
	name := "renamed"
	if _, _, err := svc.Update(f.ctx, "user1", legacy.ID, UpdateProviderInput{Name: &name, Config: map[string]string{"host": "h2"}}); err != nil {
		t.Fatalf("an unrelated save of a legacy reference must not need secrets.use: %v", err)
	}
	after := f.storedConfig(t, legacy.ID)
	if after["bind_password"] != before || after[coresecrets.ConfigLinksKey] != "" {
		t.Fatalf("legacy literal changed: %v", after)
	}
	if f.refCount(t, f.secret.ID) != refsBefore {
		t.Fatal("an unrelated save created a link reference")
	}
}

func TestIdentityDeleteRemovesConfigLinkReferences(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)

	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err == nil {
		t.Fatal("a secret linked from a provider config was deletable")
	}
	if err := svc.Delete(f.ctx, p.ID); err != nil {
		t.Fatalf("delete provider: %v", err)
	}
	if n := f.refCount(t, f.secret.ID); n != 0 {
		t.Fatalf("link references after delete = %d", n)
	}
	// LinkReferences hides rows whose owner is gone; the raw table must be clean too.
	var raw int
	if err := svc.db.QueryRowContext(f.ctx,
		"SELECT COUNT(*) FROM secret_references WHERE resource_type = ? AND resource_id = ?",
		resourceLinkPrefix+providersTable, p.ID).Scan(&raw); err != nil || raw != 0 {
		t.Fatalf("raw reference rows after delete = %d %v, want 0", raw, err)
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("deleting the secret after its provider is gone: %v", err)
	}
}

// TestIdentityConfigLinksLeaveClientSecretColumnAlone: a client secret linked by
// its column and a bind password linked by config coexist without touching each other.
func TestIdentityConfigLinksLeaveClientSecretColumnAlone(t *testing.T) {
	f, svc := ldapFixture(t)
	bind := f.newSecret(t, "IDP_BIND", "b1")
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "both", ProviderType: "ldap", ClientID: "cid", ClientSecretSecretID: f.secret.ID,
		ConfigLinks: map[string]string{"bind_password": bind.ID},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := f.sentConfig(t, p.ID)
	if err != nil || got["client_secret"] != "v1" || got["bind_password"] != "b1" {
		t.Fatalf("plugin config = %v %v", got, err)
	}
	if view, err := svc.ByID(f.ctx, p.ID); err != nil || view.ClientSecretLink == nil || view.ConfigLinks["bind_password"].SecretID != bind.ID {
		t.Fatalf("view = %+v %v", view, err)
	}
	if err := svc.Delete(f.ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if f.refCount(t, f.secret.ID) != 0 || f.refCount(t, bind.ID) != 0 {
		t.Fatal("delete left a reference behind")
	}
}
