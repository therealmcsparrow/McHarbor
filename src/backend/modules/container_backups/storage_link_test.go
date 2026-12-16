// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

type allowAllVault struct{}

func (allowAllVault) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// TestBackupStorageDestinationReadsLinkedSecretThroughTheVault covers an upload
// reading a storage credential that links a vault secret: it must carry the
// secret's current value after a rotation, and fail by name when it is gone.
func TestBackupStorageDestinationReadsLinkedSecretThroughTheVault(t *testing.T) {
	svc, database := newStageService(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	svc.enc = enc
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database, "INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')")
	mustExec(t, database, `INSERT INTO storage_locations (id, name, location_type, enabled, created_at, updated_at)
		VALUES ('loc1', 'S3 offsite', 'sftp', 1, ?, ?)`, now, now)

	vault := coresecrets.NewService(database, enc, allowAllVault{})
	sec, _, err := vault.Create(ctx, "user1", "", coresecrets.CreateRequest{
		Name: "S3_SECRET", Scope: coresecrets.ScopeGlobal, Value: "vault-v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	target := coresecrets.LinkTarget{Table: "storage_locations", RowID: "loc1", Field: "secret_access_key", RowName: "S3 offsite"}
	if err := vault.Link(ctx, "user1", target, sec.ID); err != nil {
		t.Fatalf("linking: %v", err)
	}

	got, err := svc.backupStorageDestination(ctx, "loc1")
	if err != nil || got.SecretAccessKey != "vault-v1" {
		t.Fatalf("destination = %+v %v, want SecretAccessKey vault-v1", got, err)
	}
	if _, _, err := vault.Rotate(ctx, "user1", "", sec.ID, coresecrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatalf("rotating: %v", err)
	}
	got, err = svc.backupStorageDestination(ctx, "loc1")
	if err != nil || got.SecretAccessKey != "vault-v2" {
		t.Fatalf("after rotation destination = %+v %v, want vault-v2", got, err)
	}

	mustExec(t, database, "DELETE FROM secret_references WHERE secret_id = ?", sec.ID)
	mustExec(t, database, "DELETE FROM secret_versions WHERE secret_id = ?", sec.ID)
	mustExec(t, database, "DELETE FROM secrets WHERE id = ?", sec.ID)
	_, err = svc.backupStorageDestination(ctx, "loc1")
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), "S3 offsite") {
		t.Fatalf("missing secret error = %v, want ErrLinkedSecretMissing naming the location", err)
	}
}
