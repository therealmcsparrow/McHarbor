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

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/types"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// captureClient records the config BeginAuth and Test were handed, which is
// what a plugin would send to the identity provider.
type captureClient struct {
	plugin.IdentityAdapterClient
	got map[string]string
}

func (c *captureClient) BeginAuth(_ context.Context, cfg map[string]string, _ plugin.IdentityAuthRequest) (*plugin.IdentityAuthResult, error) {
	c.got = cfg
	return &plugin.IdentityAuthResult{RedirectURL: "https://idp.test/auth"}, nil
}

type linkFixture struct {
	svc    *Service
	vault  *coresecrets.Service
	secret *coresecrets.Secret
	client *captureClient
	ctx    context.Context
}

func newLinkFixture(t *testing.T) (*linkFixture, *Service) {
	t.Helper()
	svc, database := openIdentityTestDB(t)
	svc.WithAuthorizer(allowAll{})
	mustExec(t, database, "INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')")
	vault := coresecrets.NewService(database, svc.encryption, allowAll{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "IDP_SECRET", Scope: coresecrets.ScopeGlobal, Value: "v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	client := &captureClient{}
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return client, plugin.IdentityAdapterSpec{
			ProviderType: "generic_oidc",
			ConfigSchema: []types.ConfigFieldDecl{{Key: "client_secret", Type: "secret"}, {Key: "extra", Type: "string"}},
		}, true
	}
	f := &linkFixture{svc: svc, vault: vault, secret: sec, client: client, ctx: t.Context()}
	return f, svc
}

func (f *linkFixture) linkedProvider(t *testing.T) *Provider {
	t.Helper()
	return f.linkedProviderNamed(t, "corp")
}

func (f *linkFixture) linkedProviderNamed(t *testing.T, name string) *Provider {
	t.Helper()
	p, err := f.svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: name, ProviderType: "generic_oidc", ClientID: "cid", ClientSecretSecretID: f.secret.ID,
	})
	if err != nil {
		t.Fatalf("creating linked provider: %v", err)
	}
	return p
}

// sentSecret is the client secret a plugin would receive for the provider.
func (f *linkFixture) sentSecret(t *testing.T, id string) (string, error) {
	t.Helper()
	provider, err := f.svc.loadRuntimeProvider(f.ctx, id)
	if err != nil {
		t.Fatalf("loading provider: %v", err)
	}
	cfg, err := f.svc.providerToConfigMap(f.ctx, provider)
	if err != nil {
		return "", err
	}
	return cfg["client_secret"], nil
}

func (f *linkFixture) pointer(t *testing.T, id string) string {
	t.Helper()
	var pointer, legacy string
	if err := f.svc.db.QueryRowContext(f.ctx,
		"SELECT COALESCE(client_secret_secret_id, ''), client_secret FROM identity_providers WHERE id = ?", id,
	).Scan(&pointer, &legacy); err != nil {
		t.Fatalf("reading pointer: %v", err)
	}
	return pointer
}

func (f *linkFixture) storedConfig(t *testing.T, id string) map[string]string {
	t.Helper()
	cfg, err := f.svc.storedConfig(f.ctx, id)
	if err != nil {
		t.Fatalf("reading stored config: %v", err)
	}
	return cfg
}

func TestIdentityLinkThenUseSendsSecretValue(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	if got, err := f.sentSecret(t, p.ID); err != nil || got != "v1" {
		t.Fatalf("client secret = %q %v, want v1", got, err)
	}
	if _, _, err := f.vault.Rotate(f.ctx, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "v2"}); err != nil {
		t.Fatalf("rotating: %v", err)
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "v2" {
		t.Fatalf("client secret after rotate = %q %v, want v2", got, err)
	}

	// The same value reaches the plugin's BeginAuth, not just the config map.
	if _, err := svc.db.ExecContext(f.ctx, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginAuth(f.ctx, p.ID, "https://mcharbor.test"); err != nil {
		t.Fatalf("BeginAuth: %v", err)
	}
	if f.client.got["client_secret"] != "v2" {
		t.Fatalf("plugin received client_secret %q, want v2", f.client.got["client_secret"])
	}
}

func TestIdentityLinkedLdapHostConfigUsesVaultValue(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	if _, err := svc.db.ExecContext(f.ctx, "UPDATE identity_providers SET enabled = 1, provider_type = 'ldap' WHERE id = ?", p.ID); err != nil {
		t.Fatal(err)
	}
	host := NewHostProvisioner(svc.db, svc.encryption, nil)
	got, err := host.ExternalProviderConfig(f.ctx, p.ID, "ldap")
	if err != nil || got["client_secret"] != "v1" {
		t.Fatalf("host config = %v %v, want the vault value", got, err)
	}
}

func TestIdentitySaveWithoutFieldKeepsLink(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	pointer := f.pointer(t, p.ID)

	name, empty := "renamed", ""
	for _, in := range []UpdateProviderInput{{Name: &name}, {ClientSecret: &empty}} {
		if _, change, err := svc.Update(f.ctx, "user1", p.ID, in); err != nil || change.Unlinked {
			t.Fatalf("update %+v: change %+v err %v", in, change, err)
		}
		if got := f.pointer(t, p.ID); got != pointer {
			t.Fatalf("pointer = %q after %+v, want %q", got, in, pointer)
		}
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "v1" {
		t.Fatalf("client secret = %q %v", got, err)
	}
}

func TestIdentityOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	own := "own-secret"
	_, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecret: &own})
	if err != nil || !change.Unlinked {
		t.Fatalf("update: change %+v err %v", change, err)
	}
	if got := f.pointer(t, p.ID); got != "" {
		t.Fatalf("pointer = %q, want cleared", got)
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "own-secret" {
		t.Fatalf("client secret = %q %v, want the own value", got, err)
	}
	now, err := f.vault.ByID(f.ctx, f.secret.ID)
	if err != nil || now.Version != f.secret.Version {
		t.Fatalf("secret version = %v (%v), want unchanged %d", now, err, f.secret.Version)
	}
	if refs, err := f.vault.LinkReferences(f.ctx, f.secret.ID); err != nil || len(refs) != 0 {
		t.Fatalf("link references = %v %v, want none", refs, err)
	}
}

func TestIdentityOwnValueWithRefusedRequestLeavesLinkIntact(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	pointer := f.pointer(t, p.ID)

	own := "own-secret"
	// Another part of the request is refused (a config change with the adapter gone).
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return nil, plugin.IdentityAdapterSpec{}, false
	}
	_, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecret: &own, Config: map[string]string{"extra": "x"}})
	if !errors.Is(err, ErrIdentityAdapterUnavailable) {
		t.Fatalf("err = %v, want ErrIdentityAdapterUnavailable", err)
	}
	if got := f.pointer(t, p.ID); got != pointer {
		t.Fatalf("a refused request changed the pointer to %q", got)
	}
	if refs, err := f.vault.LinkReferences(f.ctx, f.secret.ID); err != nil || len(refs) != 1 {
		t.Fatalf("link references = %v %v, want the one still in place", refs, err)
	}
}

func TestIdentityUnlinkLeavesClientSecretEmpty(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	if _, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecretUnlink: true}); err != nil || !change.Unlinked {
		t.Fatalf("unlink: change %+v err %v", change, err)
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "" {
		t.Fatalf("client secret = %q %v, want empty", got, err)
	}
	if _, err := f.vault.ByID(f.ctx, f.secret.ID); err != nil {
		t.Fatalf("the secret itself must survive an unlink: %v", err)
	}
}

func TestIdentityValueAndSecretIDTogetherRefused(t *testing.T) {
	f, svc := newLinkFixture(t)

	cases := map[string]CreateProviderInput{
		"top-level value": {Name: "a", ProviderType: "generic_oidc", ClientSecret: "x", ClientSecretSecretID: f.secret.ID},
		"config value": {Name: "b", ProviderType: "generic_oidc", ClientSecretSecretID: f.secret.ID,
			Config: map[string]string{"client_secret": "x"}},
	}
	for name, in := range cases {
		if _, err := svc.Create(f.ctx, "user1", in); !errors.Is(err, ErrLinkAndValue) {
			t.Errorf("%s: err = %v, want ErrLinkAndValue", name, err)
		}
	}
	var rows int
	if err := svc.db.QueryRowContext(f.ctx, "SELECT COUNT(*) FROM identity_providers").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows after refused creates = %d %v, want 0", rows, err)
	}

	p := f.linkedProvider(t)
	own := "x"
	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecret: &own, ClientSecretSecretID: f.secret.ID}); !errors.Is(err, ErrLinkAndValue) {
		t.Errorf("update with both: err = %v, want ErrLinkAndValue", err)
	}
}

func TestIdentityLinkRefusesOtherScopeAndWritesNothing(t *testing.T) {
	f, svc := newLinkFixture(t)
	mustExec(t, svc.db, "INSERT INTO environments (id, name) VALUES ('envA', 'A')")
	env := "envA"
	scoped, _, err := f.vault.Create(f.ctx, "user1", env, coresecrets.CreateRequest{
		Name: "ENV_ONLY", Scope: coresecrets.ScopeEnvironment, EnvironmentID: &env, Value: "e",
	})
	if err != nil {
		t.Fatalf("creating environment secret: %v", err)
	}
	_, err = svc.Create(f.ctx, "user1", CreateProviderInput{Name: "x", ProviderType: "generic_oidc", ClientSecretSecretID: scoped.ID})
	if !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("err = %v, want ErrLinkScopeDenied", err)
	}
	var rows int
	if err := svc.db.QueryRowContext(f.ctx, "SELECT COUNT(*) FROM identity_providers").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows after a refused link = %d %v, want 0", rows, err)
	}
}

func TestIdentityResponseHasLinkNotValue(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	got, err := svc.ByID(f.ctx, p.ID)
	if err != nil || got.ClientSecretLink == nil || got.ClientSecretLink.SecretID != f.secret.ID || got.ClientSecretLink.Name != "IDP_SECRET" {
		t.Fatalf("link view = %+v %v", got.ClientSecretLink, err)
	}
	list, err := svc.List(f.ctx)
	if err != nil || len(list) != 1 || list[0].ClientSecretLink == nil {
		t.Fatalf("list = %+v %v", list, err)
	}
	for _, v := range []any{got, list} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"v1"`) {
			t.Fatalf("response carries the secret value: %s", raw)
		}
		if !strings.Contains(string(raw), `"clientSecretLink":{"secretId":"`+f.secret.ID) {
			t.Fatalf("response lacks clientSecretLink: %s", raw)
		}
	}

	own, err := svc.Create(f.ctx, "user1", CreateProviderInput{Name: "plain", ProviderType: "generic_oidc", ClientSecret: "own"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(own)
	if err != nil || !strings.Contains(string(raw), `"clientSecretLink":null`) {
		t.Fatalf("own-value response = %s %v, want clientSecretLink null", raw, err)
	}
}

func TestIdentityMissingLinkedSecretErrorNamesIt(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	if _, err := svc.db.ExecContext(f.ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(f.ctx, "DELETE FROM secrets WHERE id = ?", f.secret.ID); err != nil {
		t.Fatalf("deleting the secret behind the link: %v", err)
	}

	_, err := f.sentSecret(t, p.ID)
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), f.secret.ID) {
		t.Fatalf("err = %v, want ErrLinkedSecretMissing naming %s", err, f.secret.ID)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrIdentityLinkedSecretMissing || status != http.StatusConflict {
		t.Fatalf("mapped to %v %v %v", code, status, ok)
	}

	if _, err := svc.db.ExecContext(f.ctx, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID); err != nil {
		t.Fatal(err)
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
	if err != nil || got.ClientSecretLink == nil || !got.ClientSecretLink.Missing {
		t.Fatalf("view of a broken link = %+v %v, want missing", got.ClientSecretLink, err)
	}
}

func TestIdentityDeleteRowRemovesLinkReferences(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err == nil {
		t.Fatal("a linked secret was deletable")
	}
	if err := svc.Delete(f.ctx, p.ID); err != nil {
		t.Fatalf("delete provider: %v", err)
	}
	if refs, err := f.vault.LinkReferences(f.ctx, f.secret.ID); err != nil || len(refs) != 0 {
		t.Fatalf("link references after delete = %v %v", refs, err)
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("deleting the secret after its provider is gone: %v", err)
	}
}

// TestIdentityStaleConfigCopyDoesNotOverrideLink: the plugin config map can
// carry its own client_secret; while the column links, that copy must neither
// override the vault value on the way to the plugin, nor reach an editor view,
// nor survive a save.
func TestIdentityStaleConfigCopyDoesNotOverrideLink(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	if _, err := svc.db.ExecContext(f.ctx,
		`UPDATE identity_providers SET config = ? WHERE id = ?`, `{"client_secret":"stale-plain","extra":"keep"}`, p.ID); err != nil {
		t.Fatal(err)
	}

	if got, err := f.sentSecret(t, p.ID); err != nil || got != "v1" {
		t.Fatalf("plugin would receive %q %v, want the vault value v1", got, err)
	}
	view, err := svc.ByID(f.ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, leaked := view.Config["client_secret"]; leaked || view.Config["extra"] != "keep" {
		t.Fatalf("editor config = %v, want extra kept and client_secret gone", view.Config)
	}

	name := "renamed"
	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Name: &name}); err != nil {
		t.Fatal(err)
	}
	stored := f.storedConfig(t, p.ID)
	if _, kept := stored["client_secret"]; kept || stored["extra"] != "keep" {
		t.Fatalf("stored config after a save = %v, want the stale copy stripped", stored)
	}
}

// TestIdentityConfigFormSaveKeepsLink: an edit-dialog save that leaves the
// client_secret blank (the untouched-secret case) must not unlink the field.
func TestIdentityConfigFormSaveKeepsLink(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	pointer := f.pointer(t, p.ID)

	_, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{
		Config: map[string]string{"client_secret": "", "extra": "y"},
	})
	if err != nil || change.Unlinked {
		t.Fatalf("update: change %+v err %v", change, err)
	}
	if got := f.pointer(t, p.ID); got != pointer {
		t.Fatalf("pointer = %q, want %q kept", got, pointer)
	}
	if _, kept := f.storedConfig(t, p.ID)["client_secret"]; kept {
		t.Fatal("the form's copy was stored beside the link")
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "v1" {
		t.Fatalf("client secret = %q %v, want v1", got, err)
	}
}

// TestIdentityConfigValueOnLinkedFieldReplacesLink: the editor view hides the
// key while linked, so a value typed into the plugin form is an own value that
// replaces the link, like a top-level one.
func TestIdentityConfigValueOnLinkedFieldReplacesLink(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	_, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Config: map[string]string{"client_secret": "new"}})
	if err != nil || !change.Unlinked || change.UnlinkedSecretID != f.secret.ID {
		t.Fatalf("update: change %+v err %v, want the unlink of %s reported", change, err, f.secret.ID)
	}
	if got := f.pointer(t, p.ID); got != "" {
		t.Fatalf("pointer = %q, want cleared", got)
	}
	if _, err := svc.db.ExecContext(f.ctx, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BeginAuth(f.ctx, p.ID, "https://mcharbor.test"); err != nil {
		t.Fatalf("BeginAuth: %v", err)
	}
	if f.client.got["client_secret"] != "new" {
		t.Fatalf("plugin received client_secret %q, want new", f.client.got["client_secret"])
	}
	now, err := f.vault.ByID(f.ctx, f.secret.ID)
	if err != nil || now.Version != f.secret.Version {
		t.Fatalf("secret version = %v (%v), want unchanged %d", now, err, f.secret.Version)
	}
	if refs, err := f.vault.LinkReferences(f.ctx, f.secret.ID); err != nil || len(refs) != 0 {
		t.Fatalf("link references = %v %v, want none", refs, err)
	}
}

func TestIdentityRelinkAuditsBothSecrets(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	other, _, err := f.vault.Create(f.ctx, "user1", "", coresecrets.CreateRequest{
		Name: "IDP_OTHER", Scope: coresecrets.ScopeGlobal, Value: "o1",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, change, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecretSecretID: other.ID})
	if err != nil {
		t.Fatalf("relink: %v", err)
	}
	if change.LinkedSecretID != other.ID || !change.Unlinked || change.UnlinkedSecretID != f.secret.ID {
		t.Fatalf("change = %+v, want %s linked and %s unlinked", change, other.ID, f.secret.ID)
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "o1" {
		t.Fatalf("client secret = %q %v, want o1", got, err)
	}
}

// TestIdentityUnlinkNeedsValueWhenProtocolRequiresSecret: an OIDC provider may
// not be unlinked to an empty secret; SAML and LDAP may.
func TestIdentityUnlinkNeedsValueWhenProtocolRequiresSecret(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)
	pointer := f.pointer(t, p.ID)
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return f.client, plugin.IdentityAdapterSpec{
			ProviderType: "generic_oidc",
			Capabilities: plugin.IdentityAdapterCapabilities{OIDCRedirect: true},
		}, true
	}

	_, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecretUnlink: true})
	if !errors.Is(err, ErrClientSecretRequired) {
		t.Fatalf("err = %v, want ErrClientSecretRequired", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != i18n.ErrIdentitySecretRequired || status != http.StatusBadRequest {
		t.Fatalf("mapped to %v %v %v", code, status, ok)
	}
	if got := f.pointer(t, p.ID); got != pointer {
		t.Fatalf("a refused unlink changed the pointer to %q", got)
	}

	own := "own"
	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecret: &own}); err != nil {
		t.Fatalf("replacing with an own value: %v", err)
	}

	// SAML/LDAP-style adapter: no OIDC flow, no required client_secret.
	svc.lookupAdapter = func(string) (plugin.IdentityAdapterClient, plugin.IdentityAdapterSpec, bool) {
		return f.client, plugin.IdentityAdapterSpec{ProviderType: "saml_2_0"}, true
	}
	q := f.linkedProviderNamed(t, "saml")
	if _, change, err := svc.Update(f.ctx, "user1", q.ID, UpdateProviderInput{ClientSecretUnlink: true}); err != nil || !change.Unlinked {
		t.Fatalf("unlink on a SAML-type provider: change %+v err %v", change, err)
	}
}

func TestIdentityConfigOwnValueStillWritesWhenUnlinked(t *testing.T) {
	f, svc := newLinkFixture(t)
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{Name: "plain", ProviderType: "generic_oidc", ClientSecret: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Config: map[string]string{"client_secret": "second"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "second" {
		t.Fatalf("client secret = %q %v, want the config form's own value", got, err)
	}
}
