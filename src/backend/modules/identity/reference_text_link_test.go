// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func (f *linkFixture) providerCount(t *testing.T, name string) int {
	t.Helper()
	var n int
	if err := f.svc.db.QueryRowContext(f.ctx, "SELECT COUNT(*) FROM identity_providers WHERE name = ?", name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *linkFixture) assertNoLiteral(t *testing.T, id string) {
	t.Helper()
	var legacy string
	if err := f.svc.db.QueryRowContext(f.ctx, "SELECT client_secret FROM identity_providers WHERE id = ?", id).Scan(&legacy); err != nil {
		t.Fatal(err)
	}
	if legacy != "" {
		plain, err := f.svc.encryption.Decrypt(legacy)
		if err != nil || plain != "" {
			t.Fatalf("a literal client secret %q was stored beside the link (%v)", plain, err)
		}
	}
	if _, has := f.storedConfig(t, id)["client_secret"]; has {
		t.Fatalf("the reference text stayed in the config blob: %v", f.storedConfig(t, id))
	}
}

func TestIdentityMirroredReferenceTextLinks(t *testing.T) {
	f, svc := ldapFixture(t)
	ref := " ${secret:IDP_SECRET} "

	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", Config: map[string]string{"client_secret": ref, "host": "ldap.test"},
	})
	if err != nil {
		t.Fatalf("Create with a mirrored reference: %v", err)
	}
	if p.ClientSecretLink == nil || p.ClientSecretLink.SecretID != f.secret.ID {
		t.Fatalf("link = %+v; want the IDP_SECRET link", p.ClientSecretLink)
	}
	f.assertNoLiteral(t, p.ID)
	if got, err := f.sentSecret(t, p.ID); err != nil || got != "v1" {
		t.Fatalf("value sent = %q %v; want the vault value", got, err)
	}

	own, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir2", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, change, err := svc.Update(f.ctx, "user1", own.ID, UpdateProviderInput{Config: map[string]string{"client_secret": ref}})
	if err != nil {
		t.Fatalf("Update with a mirrored reference: %v", err)
	}
	if change.LinkedSecretID != f.secret.ID || updated.ClientSecretLink == nil {
		t.Fatalf("change = %+v link = %+v; want the link reported for the audit", change, updated.ClientSecretLink)
	}
	f.assertNoLiteral(t, own.ID)
	if got, err := f.sentSecret(t, own.ID); err != nil || got != "v1" {
		t.Fatalf("value sent after update = %q %v; want the vault value", got, err)
	}
}

func TestIdentityMirroredReferenceTextNeedsSecretsUse(t *testing.T) {
	f, svc := ldapFixture(t)
	svc.WithAuthorizer(denyUse{})
	ref := "${secret:IDP_SECRET}"

	_, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "denied", ProviderType: "ldap", ClientID: "cid", Config: map[string]string{"client_secret": ref},
	})
	if !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("Create error = %v; want ErrLinkScopeDenied", err)
	}
	if _, status, ok := linkErrorStatus(err); !ok || status != http.StatusForbidden {
		t.Fatalf("status = %d %v; want 403", status, ok)
	}
	if n := f.providerCount(t, "denied"); n != 0 {
		t.Fatalf("a refused create left %d rows", n)
	}

	svc.WithAuthorizer(allowAll{})
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.WithAuthorizer(denyUse{})
	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Config: map[string]string{"client_secret": ref}}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("Update error = %v; want ErrLinkScopeDenied", err)
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["client_secret"] != "own-client" {
		t.Fatalf("a refused save changed the client secret to %q (%v)", got["client_secret"], err)
	}
}

func TestIdentityMirroredReferenceTextUnresolved(t *testing.T) {
	f, svc := ldapFixture(t)

	_, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "unresolved", ProviderType: "ldap", ClientID: "cid", Config: map[string]string{"client_secret": "${secret:NO_SUCH}"},
	})
	if !errors.Is(err, coresecrets.ErrConfigLinkUnresolved) {
		t.Fatalf("Create error = %v; want ErrConfigLinkUnresolved", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || status != http.StatusBadRequest || code != ErrIdentityLinkUnresolved {
		t.Fatalf("linkErrorStatus = %q %d %v; want the unresolved code with a 400", code, status, ok)
	}
	if n := f.providerCount(t, "unresolved"); n != 0 {
		t.Fatalf("a refused create left %d rows", n)
	}
}

func TestIdentityTopLevelReferenceTextStillRefused(t *testing.T) {
	f, svc := ldapFixture(t)
	text := "${secret:IDP_SECRET}"

	if _, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "typed", ProviderType: "ldap", ClientID: "cid", ClientSecret: text,
		Config: map[string]string{"client_secret": text},
	}); !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Create error = %v; want ErrReferenceText", err)
	}
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{ClientSecret: &text}); !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Update error = %v; want ErrReferenceText", err)
	}
}
