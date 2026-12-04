// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// vaultAllowAll lets the fixture write a global secret without seeding roles.
type vaultAllowAll struct{}

func (vaultAllowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

func TestVaultSecretResolverSeesOnlyTheBuildersOwnSecrets(t *testing.T) {
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "vault.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Logf("closing database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('admin', 'admin', 'x')`,
		`INSERT INTO environments (id, name) VALUES ('env-a', 'a'), ('env-b', 'b')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	vault := coresecrets.NewService(database, enc, vaultAllowAll{})
	ctx := context.Background()
	envA, envB, stack := "env-a", "env-b", "web"
	for _, req := range []coresecrets.CreateRequest{
		{Name: "GLOBAL_TOKEN", Scope: coresecrets.ScopeGlobal, Value: "global-value"},
		{Name: "SHARED", Scope: coresecrets.ScopeGlobal, Value: "global-shared"},
		{Name: "SHARED", Scope: coresecrets.ScopeEnvironment, EnvironmentID: &envA, Value: "env-a-shared"},
		{Name: "B_ONLY", Scope: coresecrets.ScopeEnvironment, EnvironmentID: &envB, Value: "env-b-value"},
		{Name: "STACK_ONLY", Scope: coresecrets.ScopeStack, EnvironmentID: &envA, StackName: &stack, Value: "stack-value"},
	} {
		if _, _, err := vault.Create(ctx, "admin", "", req); err != nil {
			t.Fatalf("create %s: %v", req.Name, err)
		}
	}

	r := NewVaultSecretResolver(database, enc, rbac.NewService(database))
	for _, c := range []struct {
		env, name string
		want      bool
	}{
		{"env-a", "SHARED", true},
		{"env-a", "GLOBAL_TOKEN", false},
		{"env-a", "B_ONLY", false},
		{"env-a", "STACK_ONLY", false},
		{"env-b", "B_ONLY", true},
		{"env-b", "SHARED", false},
	} {
		got, err := r.EnvironmentSecretExists(ctx, c.env, c.name)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("EnvironmentSecretExists(%s, %s) = %v, want %v", c.env, c.name, got, c.want)
		}
	}
	got, err := r.ResolveValue(ctx, "${secret:SHARED}", coresecrets.ResolveScope{EnvironmentID: "env-a"}, "")
	if err != nil || got != "env-a-shared" {
		t.Fatalf("an environment secret must win over a global one of the same name, got %q, %v", got, err)
	}
}
