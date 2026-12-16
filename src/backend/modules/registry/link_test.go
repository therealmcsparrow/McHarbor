// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

type linkFixture struct {
	svc     *Service
	vault   *coresecrets.Service
	db      *sql.DB
	secret  *coresecrets.Secret
	context context.Context
}

func newLinkFixture(t *testing.T) *linkFixture {
	t.Helper()
	dir := t.TempDir()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "r.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')"); err != nil {
		t.Fatal(err)
	}
	vault := coresecrets.NewService(database, enc, allowAll{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "GHCR_TOKEN", Scope: coresecrets.ScopeGlobal, Value: "vault-v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	return &linkFixture{
		svc: NewService(database, enc).WithAuthorizer(allowAll{}), vault: vault, db: database,
		secret: sec, context: t.Context(),
	}
}

func (f *linkFixture) linkedRegistry(t *testing.T) *Registry {
	t.Helper()
	reg, err := f.svc.Create(f.context, "user1", CreateRegistryInput{
		Name: "ghcr", URL: "https://ghcr.io", Username: "bot", PasswordSecretID: f.secret.ID,
	})
	if err != nil {
		t.Fatalf("creating linked registry: %v", err)
	}
	return reg
}

func TestRegistryLinkThenUseSendsSecretValue(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)

	_, pass, found, err := f.svc.CredentialsByID(f.context, reg.ID)
	if err != nil || !found || pass != "vault-v1" {
		t.Fatalf("CredentialsByID = %q %v %v, want vault-v1", pass, found, err)
	}
	if _, _, err := f.vault.Rotate(f.context, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatalf("rotating: %v", err)
	}
	_, pass, _, err = f.svc.CredentialsByID(f.context, reg.ID)
	if err != nil || pass != "vault-v2" {
		t.Fatalf("after rotate CredentialsByID = %q %v, want vault-v2", pass, err)
	}
	_, pass, found, err = f.svc.CredentialsForHost(f.context, "ghcr.io")
	if err != nil || !found || pass != "vault-v2" {
		t.Fatalf("CredentialsForHost = %q %v %v, want vault-v2", pass, found, err)
	}
}

func TestRegistrySaveWithoutFieldKeepsLink(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)

	name := "renamed"
	empty := ""
	for _, in := range []UpdateRegistryInput{{Name: &name}, {Password: &empty}} {
		if _, _, err := f.svc.Update(f.context, "user1", reg.ID, in); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, err := f.svc.ByID(f.context, reg.ID)
		if err != nil || got.PasswordLink == nil || got.PasswordLink.SecretID != f.secret.ID {
			t.Fatalf("link lost after %+v: %+v %v", in, got, err)
		}
	}
	_, pass, _, err := f.svc.CredentialsByID(f.context, reg.ID)
	if err != nil || pass != "vault-v1" {
		t.Fatalf("credential = %q %v, want vault-v1", pass, err)
	}
}

func TestRegistryOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)

	own := "my-own"
	_, change, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{Password: &own})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !change.Unlinked || change.LinkedSecretID != "" {
		t.Fatalf("change = %+v, want the implicit unlink reported", change)
	}
	got, err := f.svc.ByID(f.context, reg.ID)
	if err != nil || got.PasswordLink != nil {
		t.Fatalf("link still present: %+v %v", got, err)
	}
	_, pass, _, err := f.svc.CredentialsByID(f.context, reg.ID)
	if err != nil || pass != "my-own" {
		t.Fatalf("credential = %q %v, want my-own", pass, err)
	}
	sec, err := f.vault.ByID(f.context, f.secret.ID)
	if err != nil || sec.Version != f.secret.Version {
		t.Fatalf("user secret version = %v (%v), want unchanged %d", sec, err, f.secret.Version)
	}
	refs, err := f.vault.LinkReferences(f.context, f.secret.ID)
	if err != nil || len(refs) != 0 {
		t.Fatalf("link references after unlink = %v %v", refs, err)
	}
}

func TestRegistryUnlinkLeavesFieldEmpty(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)
	if _, _, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{PasswordUnlink: true}); err != nil {
		t.Fatalf("update: %v", err)
	}
	_, pass, _, err := f.svc.CredentialsByID(f.context, reg.ID)
	if err != nil || pass != "" {
		t.Fatalf("credential = %q %v, want empty", pass, err)
	}
}

func TestRegistryResponseHasLinkNotValue(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)

	items, _, err := f.svc.List(f.context, 1, 25)
	if err != nil || len(items) != 1 {
		t.Fatalf("list = %v %v", items, err)
	}
	for _, v := range []any{items[0], reg} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if strings.Contains(body, "vault-v1") {
			t.Fatalf("response carries the value: %s", body)
		}
		var decoded struct {
			PasswordLink *struct {
				SecretID string `json:"secretId"`
				Name     string `json:"name"`
				Version  int    `json:"version"`
			} `json:"passwordLink"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.PasswordLink == nil || decoded.PasswordLink.SecretID != f.secret.ID ||
			decoded.PasswordLink.Name != "GHCR_TOKEN" || decoded.PasswordLink.Version != 1 {
			t.Fatalf("passwordLink = %+v in %s", decoded.PasswordLink, body)
		}
	}
}

func TestRegistryMissingLinkedSecretErrorNamesIt(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)
	if _, err := f.db.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("DELETE FROM secrets WHERE id = ?", f.secret.ID); err != nil {
		t.Fatalf("deleting secret: %v", err)
	}

	_, _, _, err := f.svc.CredentialsByID(f.context, reg.ID)
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), f.secret.ID) ||
		!strings.Contains(err.Error(), "ghcr") {
		t.Fatalf("CredentialsByID err = %v, want missing naming secret and registry", err)
	}
	if _, err := f.svc.TestConnection(f.context, reg.ID); !errors.Is(err, coresecrets.ErrLinkedSecretMissing) {
		t.Fatalf("TestConnection err = %v, want ErrLinkedSecretMissing", err)
	}
	got, err := f.svc.ByID(f.context, reg.ID)
	if err != nil || got.PasswordLink == nil || !got.PasswordLink.Missing || got.PasswordLink.SecretID != f.secret.ID {
		t.Fatalf("view = %+v %v, want a missing link", got, err)
	}
}

func TestRegistryDeleteRowRemovesLinkReferences(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)
	if err := f.vault.Delete(f.context, f.secret.ID, true); !errors.Is(err, coresecrets.ErrLinkedInUse) {
		t.Fatalf("delete while linked = %v, want ErrLinkedInUse", err)
	}
	deleted, err := f.svc.Delete(f.context, reg.ID)
	if err != nil || !deleted {
		t.Fatalf("delete registry = %v %v", deleted, err)
	}
	if err := f.vault.Delete(f.context, f.secret.ID, false); err != nil {
		t.Fatalf("secret still blocked after the row went: %v", err)
	}
}

func TestRegistryCreateWithBadLinkLeavesNoRow(t *testing.T) {
	f := newLinkFixture(t)
	_, err := f.svc.Create(f.context, "user1", CreateRegistryInput{
		Name: "x", URL: "https://x.test", PasswordSecretID: "nope",
	})
	if !errors.Is(err, coresecrets.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM registries").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d %v, want 0", n, err)
	}
}

type denyAll struct{}

func (denyAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return false, nil
}

func TestRegistryRefusedLinkLeavesEverythingUnchanged(t *testing.T) {
	f := newLinkFixture(t)
	reg := f.linkedRegistry(t)
	other, _, err := f.vault.Create(f.context, "user1", "", coresecrets.CreateRequest{
		Name: "OTHER", Scope: coresecrets.ScopeGlobal, Value: "other-v1",
	})
	if err != nil {
		t.Fatal(err)
	}

	denied := NewService(f.db, f.svc.enc).WithAuthorizer(denyAll{})
	renamed := "renamed"
	_, _, err = denied.Update(f.context, "user1", reg.ID, UpdateRegistryInput{Name: &renamed, PasswordSecretID: other.ID})
	if !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("err = %v, want ErrLinkScopeDenied", err)
	}
	got, err := f.svc.ByID(f.context, reg.ID)
	if err != nil || got.Name != "ghcr" || got.PasswordLink == nil || got.PasswordLink.SecretID != f.secret.ID {
		t.Fatalf("a refused request changed the row: %+v %v", got, err)
	}
}

func TestRegistryEmptyPasswordStillClearsAnAdoptedSystemPointer(t *testing.T) {
	f := newLinkFixture(t)
	reg, err := f.svc.Create(f.context, "user1", CreateRegistryInput{Name: "plain", URL: "https://plain.test", Password: "adopted-pw"})
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range coresecrets.LegacyCatalog() {
		if spec.Table == "registries" && spec.ValueColumn == "password" {
			if err := f.vault.AdoptLegacyColumns(f.context, spec); err != nil {
				t.Fatalf("adopting: %v", err)
			}
		}
	}
	var pointer sql.NullString
	if err := f.db.QueryRow("SELECT password_secret_id FROM registries WHERE id = ?", reg.ID).Scan(&pointer); err != nil || pointer.String == "" {
		t.Fatalf("adoption did not set a system pointer: %v %v", pointer, err)
	}

	empty := ""
	if _, change, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{Password: &empty}); err != nil || change.Unlinked {
		t.Fatalf("update = %+v %v, want no unlink reported for a system pointer", change, err)
	}
	if _, pass, _, err := f.svc.CredentialsByID(f.context, reg.ID); err != nil || pass != "" {
		t.Fatalf("credential = %q %v, want it cleared", pass, err)
	}
}

func TestRegistryLinkChangeIsReportedOnlyWhenSomethingChanged(t *testing.T) {
	f := newLinkFixture(t)
	reg, err := f.svc.Create(f.context, "user1", CreateRegistryInput{Name: "plain", URL: "https://plain.test", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	own := "new"
	for name, in := range map[string]UpdateRegistryInput{
		"unlink of an own value": {PasswordUnlink: true},
		"own value over an own":  {Password: &own},
	} {
		_, change, err := f.svc.Update(f.context, "user1", reg.ID, in)
		if err != nil || change != (LinkChange{}) {
			t.Errorf("%s: change = %+v %v, want nothing reported", name, change, err)
		}
	}
	_, change, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{PasswordSecretID: f.secret.ID})
	if err != nil || change.LinkedSecretID != f.secret.ID || change.Unlinked {
		t.Fatalf("link: change = %+v %v", change, err)
	}
}

func TestValidateCredentialInput(t *testing.T) {
	if err := validateCredentialInput("pw", "sec"); !errors.Is(err, ErrLinkAndValue) {
		t.Fatalf("both set = %v, want ErrLinkAndValue", err)
	}
	if err := validateCredentialInput("pw", ""); err != nil {
		t.Fatalf("value only = %v", err)
	}
	if err := validateCredentialInput("", "sec"); err != nil {
		t.Fatalf("secret only = %v", err)
	}
}

func TestLinkErrorStatus(t *testing.T) {
	cases := map[error]struct {
		code   string
		status int
	}{
		coresecrets.ErrLinkScopeDenied:     {string(ErrRegistryLinkScopeDenied), http.StatusForbidden},
		coresecrets.ErrLinkSystemSecret:    {string(ErrRegistryLinkInvalid), http.StatusBadRequest},
		coresecrets.ErrNotLinkable:         {string(ErrRegistryLinkInvalid), http.StatusBadRequest},
		ErrLinkAndValue:                    {string(ErrRegistryLinkAndValue), http.StatusBadRequest},
		coresecrets.ErrNotFound:            {string(ErrRegistrySecretNotFound), http.StatusNotFound},
		coresecrets.ErrLinkedSecretMissing: {string(ErrRegistryLinkedSecretMissing), http.StatusConflict},
	}
	for in, want := range cases {
		code, status, ok := linkErrorStatus(in)
		if !ok || string(code) != want.code || status != want.status {
			t.Errorf("%v -> %q %d %v, want %q %d", in, code, status, ok, want.code, want.status)
		}
	}
	if _, _, ok := linkErrorStatus(errors.New("boom")); ok {
		t.Error("an unrelated error must not map")
	}
}
