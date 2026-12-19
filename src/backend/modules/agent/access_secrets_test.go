// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// accessAuthz grants permissions per user and names no roles.
type accessAuthz map[string][]rbac.Permission

func (a accessAuthz) HasPermission(_ context.Context, userID, _ string, perm rbac.Permission) (bool, error) {
	return slices.Contains(a[userID], perm), nil
}

func (accessAuthz) RoleIDs(context.Context, string, string) ([]string, error) { return nil, nil }

// accessFixture is an environment and a global vault secret, with the secrets module's folder
// tables added by hand (this package does not link that module, so its migration is not run).
func accessFixture(t *testing.T) (*Service, accessAuthz, string) {
	t.Helper()
	database := openDB(t)
	enc := ringedEncryption(t, false)
	for _, stmt := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('admin', 'admin', 'x'), ('op', 'op', 'x')`,
		`INSERT INTO environments (id, name, created_at, updated_at) VALUES ('env1', 'env1', 'x', 'x')`,
		`CREATE TABLE secret_folders (id TEXT PRIMARY KEY, path TEXT NOT NULL UNIQUE, path_key VARCHAR(64) NOT NULL UNIQUE, created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE secret_folder_grants (id TEXT PRIMARY KEY, folder_id TEXT NOT NULL, principal_type TEXT NOT NULL, principal_id TEXT NOT NULL, action TEXT NOT NULL, created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	authz := accessAuthz{"admin": {rbac.PermSecretsManage, rbac.PermSecretsManageGlobal, "secrets.use"}}
	sec, _, err := secrets.NewService(database, enc, authz).Create(t.Context(), "admin", "", secrets.CreateRequest{Name: "DEPLOY_KEY", Kind: secrets.KindSSHKey, Scope: secrets.ScopeGlobal, Value: "key"})
	if err != nil {
		t.Fatal(err)
	}
	return NewService(database, enc, nil, t.TempDir()), authz, sec.ID
}

func saveWith(svc *Service, userID string, authz accessAuthz, secretID string) error {
	return svc.SaveAccess(context.Background(), "env1", userID, authz,
		AccessUpdateRequest{SSHHost: "h", SSHUser: "u", SSHAuthType: "key", SSHSecretID: secretID})
}

// TestSaveAccessNeedsSecretsUseOnTheChosenSecret: environments.manage alone no longer links any
// vault secret as the deploy key; the caller needs secrets.use where the secret lives.
func TestSaveAccessNeedsSecretsUseOnTheChosenSecret(t *testing.T) {
	svc, authz, id := accessFixture(t)
	if err := saveWith(svc, "op", authz, id); !errors.Is(err, ErrAccessSecretDenied) {
		t.Fatalf("without secrets.use: %v", err)
	}
	if err := saveWith(svc, "op", authz, "no-such-secret"); !errors.Is(err, ErrAccessSecretDenied) {
		t.Fatalf("a missing secret: %v", err)
	}
	authz["op"] = []rbac.Permission{"secrets.use"}
	if err := saveWith(svc, "op", authz, id); err != nil {
		t.Fatalf("with secrets.use: %v", err)
	}
	// Keeping the filed secret is not a new use: editing the port works without secrets.use.
	authz["op"] = nil
	if err := saveWith(svc, "op", authz, id); err != nil {
		t.Fatalf("keeping the filed secret: %v", err)
	}
}

// TestAccessHidesASecretInAFolderTheCallerCannotView: the tab names the filed secret only for a
// caller its folder lets view it.
func TestAccessHidesASecretInAFolderTheCallerCannotView(t *testing.T) {
	svc, authz, id := accessFixture(t)
	authz["op"] = []rbac.Permission{"secrets.use"}
	if err := saveWith(svc, "op", authz, id); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`UPDATE secrets SET group_name = 'keys' WHERE id = '` + id + `'`,
		`INSERT INTO secret_folders (id, path, path_key, created_at, updated_at) VALUES ('f1', 'keys', 'keys', 'x', 'x')`,
		`INSERT INTO secret_folder_grants (id, folder_id, principal_type, principal_id, action, created_at, updated_at) VALUES ('g1', 'f1', 'user', 'admin', 'view', 'x', 'x')`,
	} {
		if _, err := svc.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	hidden, err := svc.Access(t.Context(), "env1", "op", authz)
	if err != nil || hidden.SecretName != "" || hidden.SecretKind != "" {
		t.Fatalf("op sees %+v (%v)", hidden, err)
	}
	shown, err := svc.Access(t.Context(), "env1", "admin", authz)
	if err != nil || shown.SecretName != "DEPLOY_KEY" {
		t.Fatalf("admin sees %+v (%v)", shown, err)
	}
}
