// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// rolesAuthz allows every permission and names user1's roles, so folder grants on a role match.
type rolesAuthz struct{ roles []string }

func (rolesAuthz) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

func (a rolesAuthz) RoleIDs(context.Context, string, string) ([]string, error) { return a.roles, nil }

// folderVault is the vault fixture with the folder routes mounted and user1 holding role r-a.
func folderVault(t *testing.T) *vaultFixture {
	t.Helper()
	f := newVaultFixture(t)
	f.svc = f.svc.WithAuthorizer(rolesAuthz{roles: []string{"r-a"}})
	f.h.service = f.svc
	for _, id := range []string{"r-a", "r-b"} {
		if _, err := f.db.Exec("INSERT INTO roles (id, name) VALUES (?, ?)", id, id); err != nil {
			t.Fatal(err)
		}
	}
	f.mux.Get("/{id}", f.h.HandleGet)
	f.mux.Get("/{id}/versions", f.h.HandleVersions)
	f.mux.Patch("/{id}", f.h.HandlePatch)
	f.mux.Get("/list", f.h.HandleList)
	f.mux.Get("/folders", f.h.HandleListFolders)
	f.mux.Put("/folders/grants", f.h.HandlePutFolderGrants)
	f.mux.Delete("/folders", f.h.HandleDeleteFolder)
	f.mux.Post("/bulk", f.h.HandleBulk)
	return f
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// inFolder files a new secret straight into folder, past the create-time folder check.
func (f *vaultFixture) inFolder(t *testing.T, name, folder string) *coresecrets.Secret {
	t.Helper()
	sec := f.secret(t, name)
	if _, err := f.db.Exec("UPDATE secrets SET group_name = ? WHERE id = ?", folder, sec.ID); err != nil {
		t.Fatal(err)
	}
	return sec
}
