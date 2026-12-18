// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

type denyAll struct{}

func (denyAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return false, nil
}

type linkFixture struct {
	svc    *Service
	vault  *coresecrets.Service
	secret *coresecrets.Secret
	ctx    context.Context
}

func newLinkFixture(t *testing.T) *linkFixture {
	t.Helper()
	svc := newCreateTestService(t)
	if _, err := svc.db.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')"); err != nil {
		t.Fatal(err)
	}
	svc.WithAuthorizer(allowAll{})
	vault := coresecrets.NewService(svc.db, svc.enc, allowAll{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "S3_SECRET", Scope: coresecrets.ScopeGlobal, Value: "vault-v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	return &linkFixture{svc: svc, vault: vault, secret: sec, ctx: t.Context()}
}

func (f *linkFixture) linked(t *testing.T) *StorageLocation {
	t.Helper()
	in := CreateStorageLocationInput{Name: "bucket", LocationType: "sftp", Host: "sftp.invalid", BasePath: "/x"}
	in.SecretAccessKeySecretID = f.secret.ID
	loc, _, err := f.svc.Create(f.ctx, "user1", in)
	if err != nil {
		t.Fatalf("creating linked location: %v", err)
	}
	return loc
}

func (f *linkFixture) secretVersion(t *testing.T) int {
	t.Helper()
	sec, err := f.vault.ByID(f.ctx, f.secret.ID)
	if err != nil {
		t.Fatal(err)
	}
	return sec.Version
}

func TestStorageLocationsLinkThenUseSendsSecretValue(t *testing.T) {
	f := newLinkFixture(t)
	loc := f.linked(t)

	got, err := f.svc.DecryptedSecrets(f.ctx, loc.ID)
	if err != nil || got.SecretAccessKey != "vault-v1" {
		t.Fatalf("DecryptedSecrets = %+v %v, want vault-v1", got, err)
	}
	if _, _, err := f.vault.Rotate(f.ctx, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatalf("rotating: %v", err)
	}
	row, err := f.svc.loadLocationForTest(f.ctx, loc.ID)
	if err != nil || row.SecretAccessKey != "vault-v2" {
		t.Fatalf("loadLocationForTest = %+v %v, want the rotated vault-v2", row, err)
	}
	cfg := f.svc.buildLocationConfigForPlugin(row)
	if cfg["secret_access_key"] != "vault-v2" {
		t.Fatalf("plugin config secret_access_key = %q, want vault-v2", cfg["secret_access_key"])
	}
}

func TestStorageLocationsSaveWithoutFieldKeepsLink(t *testing.T) {
	f := newLinkFixture(t)
	loc := f.linked(t)

	name, empty := "renamed", ""
	for _, in := range []UpdateStorageLocationInput{{Name: &name}, {SecretAccessKey: &empty}} {
		if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, in); err != nil {
			t.Fatalf("update %+v: %v", in, err)
		}
		got, err := f.svc.ByID(f.ctx, loc.ID)
		if err != nil || got.SecretAccessKeyLink == nil || got.SecretAccessKeyLink.SecretID != f.secret.ID {
			t.Fatalf("link lost after %+v: %+v %v", in, got, err)
		}
	}
	secrets, err := f.svc.DecryptedSecrets(f.ctx, loc.ID)
	if err != nil || secrets.SecretAccessKey != "vault-v1" {
		t.Fatalf("value after save = %+v %v, want vault-v1", secrets, err)
	}
}

func TestStorageLocationsOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f := newLinkFixture(t)
	loc := f.linked(t)
	before := f.secretVersion(t)

	own, bad := "my-own", "no-such-secret"
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{
		SecretAccessKey: &own, CredentialLinks: CredentialLinks{PasswordSecretID: bad},
	}); err == nil {
		t.Fatal("a link to a missing secret was accepted")
	}
	got, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil || got.SecretAccessKeyLink == nil {
		t.Fatalf("a refused update dropped the link: %+v %v", got, err)
	}

	_, changes, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{SecretAccessKey: &own})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if c := changes["secret_access_key"]; !c.Unlinked || c.LinkedSecretID != "" {
		t.Fatalf("changes = %+v, want the implicit unlink reported", changes)
	}
	got, err = f.svc.ByID(f.ctx, loc.ID)
	if err != nil || got.SecretAccessKeyLink != nil {
		t.Fatalf("link still present: %+v %v", got, err)
	}
	secrets, err := f.svc.DecryptedSecrets(f.ctx, loc.ID)
	if err != nil || secrets.SecretAccessKey != "my-own" {
		t.Fatalf("value = %+v %v, want my-own", secrets, err)
	}
	if after := f.secretVersion(t); after != before {
		t.Fatalf("the user secret version moved %d -> %d", before, after)
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("the replaced link still pins the secret: %v", err)
	}
}

func TestStorageLocationsResponseHasLinkNotValue(t *testing.T) {
	f := newLinkFixture(t)
	loc := f.linked(t)

	one, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.svc.List(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]any{"detail": one, "list": list} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if strings.Contains(body, "vault-v1") {
			t.Fatalf("%s carries the secret value: %s", name, body)
		}
		if !strings.Contains(body, `"secretAccessKeyLink":{"secretId":"`+f.secret.ID+`"`) || !strings.Contains(body, `"name":"S3_SECRET"`) {
			t.Fatalf("%s has no link view: %s", name, body)
		}
	}
	editor, err := f.svc.EditableSecrets(f.ctx, loc.ID)
	if err != nil || editor.SecretAccessKey != "" {
		t.Fatalf("the editor reveal carries a linked value: %+v %v", editor, err)
	}
}

func TestStorageLocationsMissingLinkedSecretErrorNamesIt(t *testing.T) {
	f := newLinkFixture(t)
	loc := f.linked(t)
	// The pointer column has a foreign key, so a vanished secret needs it off on one connection.
	conn, err := f.svc.db.Conn(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { closeutil.Report(conn.Close(), "connection") }()
	for _, stmt := range []string{
		"PRAGMA foreign_keys = OFF",
		"DELETE FROM secret_references WHERE secret_id = '" + f.secret.ID + "'",
		"DELETE FROM secret_versions WHERE secret_id = '" + f.secret.ID + "'",
		"DELETE FROM secrets WHERE id = '" + f.secret.ID + "'",
	} {
		if _, err := conn.ExecContext(f.ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	for name, call := range map[string]func() error{
		"loadLocationForTest": func() error { _, err := f.svc.loadLocationForTest(f.ctx, loc.ID); return err },
		"DecryptedSecrets":    func() error { _, err := f.svc.DecryptedSecrets(f.ctx, loc.ID); return err },
	} {
		err := call()
		if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), "bucket") {
			t.Fatalf("%s error = %v, want ErrLinkedSecretMissing naming the location", name, err)
		}
	}
	if code, status, ok := linkErrorStatus(coresecrets.ErrLinkedSecretMissing); !ok || status != http.StatusConflict || code != ErrStorageLinkedSecretMissing {
		t.Fatalf("linkErrorStatus = %s %d %v", code, status, ok)
	}
	got, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil || got.SecretAccessKeyLink == nil || !got.SecretAccessKeyLink.Missing {
		t.Fatalf("the detail response does not mark the link missing: %+v %v", got, err)
	}
}

func TestStorageLocationsDeleteRowRemovesLinkReferences(t *testing.T) {
	f := newLinkFixture(t)
	loc := f.linked(t)
	if err := f.vault.Delete(f.ctx, f.secret.ID, true); !errors.Is(err, coresecrets.ErrLinkedInUse) {
		t.Fatalf("deleting a linked secret = %v, want ErrLinkedInUse", err)
	}
	if deleted, err := f.svc.Delete(f.ctx, loc.ID); err != nil || !deleted {
		t.Fatalf("Delete: %v %v", deleted, err)
	}
	var refs int
	if err := f.svc.db.QueryRow("SELECT COUNT(*) FROM secret_references WHERE secret_id = ? AND resource_type = 'link:storage_locations'", f.secret.ID).Scan(&refs); err != nil || refs != 0 {
		t.Fatalf("the deleted location left %d link references (%v)", refs, err)
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("the deleted location still pins the secret: %v", err)
	}
}

func TestStorageLocationsLinkRefusedLeavesNoRow(t *testing.T) {
	f := newLinkFixture(t)
	f.svc.WithAuthorizer(denyAll{})
	in := CreateStorageLocationInput{Name: "denied", LocationType: "sftp", Host: "sftp.invalid"}
	in.PasswordSecretID = f.secret.ID
	if _, _, err := f.svc.Create(f.ctx, "user1", in); !errors.Is(err, coresecrets.ErrLinkScopeDenied) && !errors.Is(err, coresecrets.ErrNotLinkable) {
		t.Fatalf("link without secrets.use = %v, want a refusal", err)
	}
	var n int
	if err := f.svc.db.QueryRow("SELECT COUNT(*) FROM storage_locations WHERE name = 'denied'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused create left %d rows (%v)", n, err)
	}
}

func TestStorageLocationsLinkAndValueTogetherRefused(t *testing.T) {
	f := newLinkFixture(t)
	in := CreateStorageLocationInput{Name: "both", LocationType: "sftp", Host: "sftp.invalid", Password: "typed"}
	in.PasswordSecretID = f.secret.ID
	if _, _, err := f.svc.Create(f.ctx, "user1", in); !errors.Is(err, ErrLinkAndValue) {
		t.Fatalf("value and secret together = %v, want ErrLinkAndValue", err)
	}
}

func TestStorageLocationsExplicitLinkBeatsConfigMirror(t *testing.T) {
	f := newLinkFixture(t)
	in := CreateStorageLocationInput{
		Name: "cfg", LocationType: "sftp", Host: "sftp.invalid",
		Config: map[string]string{"password": "from-config"},
	}
	in.PasswordSecretID = f.secret.ID
	loc, _, err := f.svc.Create(f.ctx, "user1", in)
	if err != nil {
		t.Fatalf("a config-mirrored value clashed with an explicit link: %v", err)
	}
	row, err := f.svc.loadLocationForTest(f.ctx, loc.ID)
	if err != nil || row.Password != "vault-v1" || row.Config["password"] != "" {
		t.Fatalf("password = %q config = %v err = %v, want the vault value only", row.Password, row.Config, err)
	}
}

func TestStorageLocationsStaleConfigCopyDoesNotOverrideLink(t *testing.T) {
	f := newLinkFixture(t)
	in := CreateStorageLocationInput{
		Name: "onedrive", LocationType: "sftp", Host: "sftp.invalid",
		Config: map[string]string{"client_secret": "old"},
	}
	loc, _, err := f.svc.Create(f.ctx, "user1", in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Linked by a body with no config, as the API, CLI or Terraform would send it.
	link := UpdateStorageLocationInput{}
	link.ClientSecretSecretID = f.secret.ID
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, link); err != nil {
		t.Fatalf("link: %v", err)
	}

	var raw string
	if err := f.svc.db.QueryRow("SELECT config FROM storage_locations WHERE id = ?", loc.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	stored, err := DecodeConfig(f.svc.enc, raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := stored["client_secret"]; ok {
		t.Fatalf("the stored config blob still carries the linked field: %v", stored)
	}

	if _, _, err := f.vault.Rotate(f.ctx, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatal(err)
	}
	item, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := (&HostBridge{service: f.svc}).buildConfig(f.ctx, item)
	if err != nil || cfg["client_secret"] != "vault-v2" {
		t.Fatalf("buildConfig client_secret = %q %v, want the rotated vault-v2", cfg["client_secret"], err)
	}
	editor, err := f.svc.EditableSecrets(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := editor.Extra["client_secret"]; ok {
		t.Fatalf("EditableSecrets.Extra carries the linked field: %v", editor.Extra)
	}
}

func TestStorageLocationsConfigFormSaveKeepsLink(t *testing.T) {
	f := newLinkFixture(t)
	in := CreateStorageLocationInput{
		Name: "onedrive", LocationType: "sftp", Host: "sftp.invalid",
		Config: map[string]string{"client_secret": "old", "drive_id": "d1"},
	}
	loc, _, err := f.svc.Create(f.ctx, "user1", in)
	if err != nil {
		t.Fatal(err)
	}
	link := UpdateStorageLocationInput{}
	link.ClientSecretSecretID = f.secret.ID
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, link); err != nil {
		t.Fatal(err)
	}
	// The form is filled from the editor reveal and saves its config back.
	editor, err := f.svc.EditableSecrets(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg := map[string]string{}
	for k, v := range editor.Extra {
		cfg[k] = v
	}
	cfg["drive_id"] = "d2"
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{Config: cfg}); err != nil {
		t.Fatalf("form save: %v", err)
	}
	got, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil || got.ClientSecretLink == nil || got.ClientSecretLink.SecretID != f.secret.ID {
		t.Fatalf("a config-form save dropped the link: %+v %v", got, err)
	}
}
