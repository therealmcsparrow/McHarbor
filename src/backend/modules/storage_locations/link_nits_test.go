// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// allowFirst grants the first n permission questions and refuses the rest, so a
// request can pass its checks and then fail in a later step.
type allowFirst struct {
	n     int64
	asked atomic.Int64
}

func (a *allowFirst) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return a.asked.Add(1) <= a.n, nil
}

// TestStorageLocationsUpdateAuditsStepsDoneBeforeALinkFails pins that the update
// and the links that did commit are audited when a later link step fails.
func TestStorageLocationsUpdateAuditsStepsDoneBeforeALinkFails(t *testing.T) {
	f := newLinkFixture(t)
	loc, _, err := f.svc.Create(f.ctx, "user1", CreateStorageLocationInput{
		Name: "bucket", LocationType: "sftp", Host: "sftp.invalid",
	})
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := f.vault.Create(f.ctx, "user1", "", coresecrets.CreateRequest{
		Name: "S3_OTHER", Scope: coresecrets.ScopeGlobal, Value: "o",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Two checks in the plan, the first Link, then the second Link is refused.
	f.svc.WithAuthorizer(&allowFirst{n: 3})

	in := UpdateStorageLocationInput{}
	in.PasswordSecretID = f.secret.ID
	in.SecretAccessKeySecretID = other.ID
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPut, "/api/storage-locations/"+loc.ID, strings.NewReader(string(body)))
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", loc.ID)
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rc)
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})
	h := &Handler{
		app: &router.AppDeps{
			DB: f.svc.db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(f.svc.db, "k"),
		},
		service: f.svc,
	}
	w := httptest.NewRecorder()
	h.HandleUpdate(w, r.WithContext(ctx))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status %d (%s), want 403 from the refused second link", w.Code, w.Body.String())
	}
	count := func(action string) int {
		var n int
		if err := f.svc.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ? AND entity_id = ?`, action, loc.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("storage_location.credential_linked"); n != 1 {
		t.Errorf("credential_linked rows = %d, want 1 for the link that committed", n)
	}
	if n := count("storage_location.updated"); n != 1 {
		t.Errorf("updated rows = %d, want 1 for the committed update", n)
	}
}

// linkedWithPreFixBlob returns a location whose client_secret is linked while its
// stored config blob still carries a stale copy of that key, as a row written
// before the blob was cleaned does.
func linkedWithPreFixBlob(t *testing.T, f *linkFixture) *StorageLocation {
	t.Helper()
	loc, _, err := f.svc.Create(f.ctx, "user1", CreateStorageLocationInput{
		Name: "onedrive", LocationType: "sftp", Host: "sftp.invalid",
		Config: map[string]string{"client_secret": "stale-copy", "drive_id": "d1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	link := UpdateStorageLocationInput{}
	link.ClientSecretSecretID = f.secret.ID
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, link); err != nil {
		t.Fatal(err)
	}
	blob, err := f.svc.encodeConfig(map[string]string{"client_secret": "stale-copy", "drive_id": "d1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.db.Exec("UPDATE storage_locations SET config = ? WHERE id = ?", blob, loc.ID); err != nil {
		t.Fatal(err)
	}
	return loc
}

// TestStorageLocationsPreFixRowKeepsStaleBlobCopyOutOfReads pins that a row whose
// blob still holds a linked key neither reaches the editor nor overrides the
// vault value sent to a plugin.
func TestStorageLocationsPreFixRowKeepsStaleBlobCopyOutOfReads(t *testing.T) {
	f := newLinkFixture(t)
	loc := linkedWithPreFixBlob(t, f)

	editor, err := f.svc.EditableSecrets(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := editor.Extra["client_secret"]; ok {
		t.Errorf("EditableSecrets.Extra carries the stale copy of a linked field: %q", v)
	}
	item, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := (&HostBridge{service: f.svc}).buildConfig(f.ctx, item)
	if err != nil || cfg["client_secret"] != "vault-v1" {
		t.Fatalf("buildConfig client_secret = %q %v, want the vault value", cfg["client_secret"], err)
	}
}

// TestStorageLocationsUpdateReadsStoredBlobInsideTheTransaction pins that the
// blob an update strips is read through the update's own transaction: a value the
// transaction has already written is the one it sees.
func TestStorageLocationsUpdateReadsStoredBlobInsideTheTransaction(t *testing.T) {
	f := newLinkFixture(t)
	loc := linkedWithPreFixBlob(t, f)
	tx, err := f.svc.db.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() }) //nolint:errcheck // a committed or already rolled back test transaction
	fresh, err := f.svc.encodeConfig(map[string]string{"client_secret": "newer", "drive_id": "d9"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, "UPDATE storage_locations SET config = ? WHERE id = ?", fresh, loc.ID); err != nil {
		t.Fatal(err)
	}

	cfg, changed, err := f.svc.storedConfigWithout(f.ctx, tx, loc.ID, map[string]bool{"client_secret": true})
	if err != nil || !changed {
		t.Fatalf("storedConfigWithout = %v, changed %v, err %v", cfg, changed, err)
	}
	if cfg["drive_id"] != "d9" {
		t.Errorf("the blob was read outside the transaction: drive_id = %q, want d9", cfg["drive_id"])
	}
	if _, ok := cfg["client_secret"]; ok {
		t.Errorf("the linked key survived the strip: %v", cfg)
	}
}

// TestStorageLocationsUpdateRetriesWhenAConfigSaveLandsMidUpdate pins the retry
// path: a config save committed between the update's read and its write fails the
// first attempt as busy, and the retry rewrites from the newer blob instead of
// overwriting it.
func TestStorageLocationsUpdateRetriesWhenAConfigSaveLandsMidUpdate(t *testing.T) {
	f := newLinkFixture(t)
	loc := linkedWithPreFixBlob(t, f)
	newer, err := f.svc.encodeConfig(map[string]string{"client_secret": "stale-copy", "drive_id": "d9"})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	afterStoredConfigRead = func() {
		calls++
		if calls == 1 {
			if _, err := f.svc.db.Exec("UPDATE storage_locations SET config = ? WHERE id = ?", newer, loc.ID); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { afterStoredConfigRead = nil })

	name := "renamed"
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{Name: &name}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if calls != 2 {
		t.Errorf("read ran %d times, want 2 (busy, then the retry)", calls)
	}
	var raw string
	if err := f.svc.db.QueryRow("SELECT config FROM storage_locations WHERE id = ?", loc.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	stored, err := DecodeConfig(f.svc.enc, raw)
	if err != nil {
		t.Fatal(err)
	}
	if stored["drive_id"] != "d9" {
		t.Errorf("the concurrent config save was overwritten: %v", stored)
	}
	if _, ok := stored["client_secret"]; ok {
		t.Errorf("the linked key survived: %v", stored)
	}
}

// TestStorageLocationsConfigFormSaveChangesAFieldAndKeepsLink is the form-save
// case with a field that really changes.
func TestStorageLocationsConfigFormSaveChangesAFieldAndKeepsLink(t *testing.T) {
	f := newLinkFixture(t)
	loc := linkedWithPreFixBlob(t, f)
	editor, err := f.svc.EditableSecrets(f.ctx, loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg := map[string]string{}
	for k, v := range editor.Extra {
		cfg[k] = v
	}
	// The edit comes after the reveal is copied in, as a user's edit follows the form fill.
	cfg["drive_id"] = "d2"
	if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, UpdateStorageLocationInput{Config: cfg}); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := f.svc.db.QueryRow("SELECT config FROM storage_locations WHERE id = ?", loc.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	stored, err := DecodeConfig(f.svc.enc, raw)
	if err != nil {
		t.Fatal(err)
	}
	if stored["drive_id"] != "d2" {
		t.Errorf("the form save did not change drive_id: %v", stored)
	}
	if _, ok := stored["client_secret"]; ok {
		t.Errorf("the saved blob carries the linked key: %v", stored)
	}
	got, err := f.svc.ByID(f.ctx, loc.ID)
	if err != nil || got.ClientSecretLink == nil || got.ClientSecretLink.SecretID != f.secret.ID {
		t.Fatalf("the form save dropped the link: %+v %v", got, err)
	}
}
