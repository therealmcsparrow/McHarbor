// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	"database/sql"
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func sftpInput(name string, cfg map[string]string) CreateStorageLocationInput {
	return CreateStorageLocationInput{Name: name, LocationType: "sftp", Host: "sftp.invalid", BasePath: "/x", Config: cfg}
}

func (f *linkFixture) rowCount(t *testing.T, name string) int {
	t.Helper()
	var n int
	if err := f.svc.db.QueryRow("SELECT COUNT(*) FROM storage_locations WHERE name = ?", name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStorageLocationsMirroredReferenceTextLinks(t *testing.T) {
	f := newLinkFixture(t)
	ref := " ${secret:S3_SECRET} "

	loc, changes, err := f.svc.Create(f.ctx, "user1", sftpInput("created", map[string]string{"secret_access_key": ref, "region": "eu"}))
	if err != nil {
		t.Fatalf("Create with a mirrored reference: %v", err)
	}
	if loc.SecretAccessKeyLink == nil || loc.SecretAccessKeyLink.SecretID != f.secret.ID {
		t.Fatalf("link = %+v; want the S3_SECRET link", loc.SecretAccessKeyLink)
	}
	if changes["secret_access_key"].LinkedSecretID != f.secret.ID {
		t.Fatalf("changes = %+v; want the link reported for the audit", changes)
	}
	var literal sql.NullString
	if err := f.svc.db.QueryRow("SELECT secret_access_key FROM storage_locations WHERE id = ?", loc.ID).Scan(&literal); err != nil || literal.String != "" {
		t.Fatalf("a literal was stored beside the link: %+v %v", literal, err)
	}
	cfg, err := f.svc.storedConfigOf(f.ctx, loc.ID)
	if err != nil || cfg["region"] != "eu" {
		t.Fatalf("stored config = %v %v; want the other field kept", cfg, err)
	}
	if _, has := cfg["secret_access_key"]; has {
		t.Fatalf("the reference text stayed in the config blob: %v", cfg)
	}
	got, err := f.svc.DecryptedSecrets(f.ctx, loc.ID)
	if err != nil || got.SecretAccessKey != "vault-v1" {
		t.Fatalf("value sent = %+v %v; want the vault value", got, err)
	}

	plain, _, err := f.svc.Create(f.ctx, "user1", sftpInput("plain", nil))
	if err != nil {
		t.Fatal(err)
	}
	_, changes, err = f.svc.Update(f.ctx, "user1", plain.ID, UpdateStorageLocationInput{Config: map[string]string{"password": ref}})
	if err != nil || changes["password"].LinkedSecretID != f.secret.ID {
		t.Fatalf("Update with a mirrored reference: changes %+v, err %v", changes, err)
	}
	if got, err := f.svc.DecryptedSecrets(f.ctx, plain.ID); err != nil || got.Password != "vault-v1" {
		t.Fatalf("value sent after update = %+v %v; want the vault value", got, err)
	}
}

func TestStorageLocationsMirroredReferenceTextNeedsSecretsUse(t *testing.T) {
	f := newLinkFixture(t)
	f.svc.WithAuthorizer(denyAll{})

	_, _, err := f.svc.Create(f.ctx, "user1", sftpInput("denied", map[string]string{"password": "${secret:S3_SECRET}"}))
	if !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("Create error = %v; want ErrLinkScopeDenied", err)
	}
	if _, status, ok := linkErrorStatus(err); !ok || status != http.StatusForbidden {
		t.Fatalf("status = %d %v; want 403", status, ok)
	}
	if n := f.rowCount(t, "denied"); n != 0 {
		t.Fatalf("a refused create left %d rows", n)
	}

	f.svc.WithAuthorizer(allowAll{})
	loc := f.linked(t)
	f.svc.WithAuthorizer(denyAll{})
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{
		Config: map[string]string{"password": "${secret:S3_SECRET}"},
	}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("Update error = %v; want ErrLinkScopeDenied", err)
	}
	var pointer sql.NullString
	if err := f.svc.db.QueryRow("SELECT password_secret_id FROM storage_locations WHERE id = ?", loc.ID).Scan(&pointer); err != nil || pointer.Valid {
		t.Fatalf("a refused update linked the password: %+v %v", pointer, err)
	}
}

func TestStorageLocationsMirroredReferenceTextUnresolved(t *testing.T) {
	f := newLinkFixture(t)

	_, _, err := f.svc.Create(f.ctx, "user1", sftpInput("unresolved", map[string]string{"password": "${secret:NO_SUCH}"}))
	if !errors.Is(err, coresecrets.ErrConfigLinkUnresolved) {
		t.Fatalf("Create error = %v; want ErrConfigLinkUnresolved", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || status != http.StatusBadRequest || code != ErrStorageLinkInvalid {
		t.Fatalf("linkErrorStatus = %q %d %v; want the generic invalid code with a 400", code, status, ok)
	}
	if n := f.rowCount(t, "unresolved"); n != 0 {
		t.Fatalf("a refused create left %d rows", n)
	}
}

func TestStorageLocationsTopLevelReferenceTextStillRefused(t *testing.T) {
	f := newLinkFixture(t)
	text := "${secret:S3_SECRET}"

	in := sftpInput("typed", map[string]string{"password": text})
	in.Password = text
	if _, _, err := f.svc.Create(f.ctx, "user1", in); !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Create error = %v; want ErrReferenceText", err)
	}
	loc := f.linked(t)
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{Password: &text}); !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Update error = %v; want ErrReferenceText", err)
	}
}
