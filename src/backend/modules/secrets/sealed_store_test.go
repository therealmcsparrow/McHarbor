// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func sealedFixture(t *testing.T) (*sql.DB, *sealedStore) {
	t.Helper()
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "sealed.db"))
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
	return database, newSealedStore(database, enc)
}

func TestSealedPermissionKeysRegistered(t *testing.T) {
	want := map[rbac.Permission]string{
		PermSecretsMountView:           "environment",
		PermSecretsBackupKeyManage:     "global",
		PermSecretsSealedStorageManage: "global",
	}
	got := map[rbac.Permission]string{}
	for _, e := range permissionEntries {
		got[e.Key] = e.Scope
	}
	for k, scope := range want {
		if got[k] != scope {
			t.Errorf("%s scope = %q, want %q", k, got[k], scope)
		}
	}
	if string(PermSecretsMountView) != "secrets.mount.view" ||
		string(PermSecretsBackupKeyManage) != "secrets.backup_key.manage" ||
		string(PermSecretsSealedStorageManage) != "secrets.sealed_storage.manage" {
		t.Errorf("key strings drifted")
	}
	if !rbac.DefaultElevatable(string(PermSecretsMountView)) {
		t.Errorf("secrets.mount.view must be elevatable by default")
	}
	if rbac.DefaultElevatable(string(PermSecretsBackupKeyManage)) {
		t.Errorf("secrets.backup_key.manage must not be elevatable")
	}
}

func TestBackupKeyRotationKeepsOldKeys(t *testing.T) {
	_, st := sealedFixture(t)
	ctx := context.Background()
	if _, _, err := st.ActiveBackupKey(ctx); !errors.Is(err, sealedsecrets.ErrNoBackupKey) {
		t.Fatalf("empty store: err = %v, want ErrNoBackupKey", err)
	}
	if err := st.SetBackupKey(ctx, "k1", []byte("first"), "u1"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetBackupKey(ctx, "k2", []byte("second"), "u1"); err != nil {
		t.Fatal(err)
	}
	id, pass, err := st.ActiveBackupKey(ctx)
	if err != nil || id != "k2" || string(pass) != "second" {
		t.Fatalf("active = %q %q %v", id, pass, err)
	}
	old, err := st.PassphraseFor(ctx, "k1")
	if err != nil || string(old) != "first" {
		t.Fatalf("PassphraseFor(k1) = %q %v", old, err)
	}
	if _, err := st.PassphraseFor(ctx, "nope"); !errors.Is(err, sealedsecrets.ErrNoBackupKey) {
		t.Fatalf("unknown key: err = %v", err)
	}
}

func TestBackupKeyStoredEncrypted(t *testing.T) {
	database, st := sealedFixture(t)
	if err := st.SetBackupKey(context.Background(), "k1", []byte("hunter2-passphrase"), "u1"); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := database.QueryRow(`SELECT passphrase_enc FROM secret_backup_keys WHERE key_id = 'k1'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw == "" || raw == "hunter2-passphrase" {
		t.Fatalf("passphrase stored in the clear: %q", raw)
	}
}

func TestAtRestDefaultsToPlain(t *testing.T) {
	_, st := sealedFixture(t)
	ctx := context.Background()
	got, err := st.AtRest(ctx, "env1")
	if err != nil || got.Mode != docker.AtRestPlain || got.Root != "" {
		t.Fatalf("default = %+v %v", got, err)
	}
	if err := st.SetAtRest(ctx, "env1", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/srv/sealed"}, "u1"); err != nil {
		t.Fatal(err)
	}
	got, err = st.AtRest(ctx, "env1")
	if err != nil || got.Mode != docker.AtRestTPM || got.Root != "/srv/sealed" {
		t.Fatalf("after set = %+v %v", got, err)
	}
	if err := st.SetAtRest(ctx, "env1", sealedsecrets.AtRest{Mode: "bogus"}, "u1"); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

func TestSealedAuthorizeView(t *testing.T) {
	sudoOK := func(*http.Request) error { return nil }
	sudoNo := func(*http.Request) error { return auth.ErrSudoRequired }
	allow := func(*http.Request, string, rbac.Permission) (bool, error) { return true, nil }
	deny := func(*http.Request, string, rbac.Permission) (bool, error) { return false, nil }
	req := func(key bool) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if key {
			r = r.WithContext(rbac.WithAPIKey(r.Context(), &rbac.APIKeyPrincipal{KeyID: "k"}))
		}
		return r
	}
	cases := []struct {
		name string
		p    *sealedPort
		r    *http.Request
		want error
	}{
		{"ok", &sealedPort{allowed: allow, sudo: sudoOK}, req(false), nil},
		{"no permission", &sealedPort{allowed: deny, sudo: sudoOK}, req(false), sealedsecrets.ErrForbidden},
		{"no sudo", &sealedPort{allowed: allow, sudo: sudoNo}, req(false), sealedsecrets.ErrSudoRequired},
		{"api key", &sealedPort{allowed: allow, sudo: sudoOK}, req(true), sealedsecrets.ErrSudoRequired},
	}
	for _, c := range cases {
		err := c.p.AuthorizeView(c.r, "env1")
		if c.want == nil {
			if err != nil {
				t.Errorf("%s: err = %v, want nil", c.name, err)
			}
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}
