// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	modsecrets "github.com/therealmcsparrow/mcharbor/modules/secrets"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
)

// pushApprovalAuthz grants secrets.use to alice in env-a only, where the source lives.
type pushApprovalAuthz struct{}

func (pushApprovalAuthz) HasPermission(_ context.Context, userID, envID string, perm rbac.Permission) (bool, error) {
	return userID == "alice" && envID == "env-a" && perm == modsecrets.PermSecretsUse, nil
}

type allowEverything struct{}

func (allowEverything) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// TestAPushSavesAnExternalReferenceOnlyWithTheListingApproval drives the real save path: the stacks
// service saving variables with nobody in the context (as a GitOps push does), the vault's
// save-time approval and the secrets module's per-source check. A push bringing in an `ext://`
// value is refused until someone with secrets.use on its source approved it for this stack (what
// listing it on the allow-list does); someone without it cannot approve it for the push.
func TestAPushSavesAnExternalReferenceOnlyWithTheListingApproval(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "push.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cerr := database.Close(); cerr != nil {
			t.Log(cerr)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO environments (id, name) VALUES ('env-a', 'a')`,
		`INSERT INTO users (id, username, password_hash) VALUES ('alice', 'alice', 'x'), ('mallory', 'mallory', 'x')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if _, err := database.Exec(`INSERT INTO stacks (id, name, environment_id, project_path, compose_file, status, created_at, updated_at)
		VALUES ('s1', 'web', 'env-a', ?, 'docker-compose.yml', 'unknown', '2026-12-18T00:00:00Z', '2026-12-18T00:00:00Z')`,
		filepath.ToSlash(filepath.Join(dir, "web"))); err != nil {
		t.Fatalf("seed stack: %v", err)
	}

	seed := secrets.NewService(database, enc, allowEverything{})
	creds, _, err := seed.Create(ctx, "", "", secrets.CreateRequest{Name: "BAO_TOKEN", Scope: secrets.ScopeGlobal, Value: "t"})
	if err != nil {
		t.Fatal(err)
	}
	store := modsecrets.NewSourceStore(database, seed)
	if _, err := store.Create(ctx, "", modsecrets.SourceRequest{Name: "vault", ProviderType: "demo_vault", EnvironmentID: "env-a",
		CredentialsSecretID: creds.ID, Mode: modsecrets.SourceModeLive}); err != nil {
		t.Fatal(err)
	}
	reg := secrets.NewCallerRegistry()
	if err := reg.Register(modsecrets.NewSourceFetcher(modsecrets.FetcherDeps{Store: store, Vault: seed, Seal: enc, Authz: pushApprovalAuthz{}})); err != nil {
		t.Fatal(err)
	}
	vault := secrets.NewServiceWithCallers(database, enc, allowEverything{}, reg)
	st := stacks.NewService(database, nil, dir, enc)
	st.SetSecretResolver(vault)

	ref := "${secret:ext://vault/prod#root}"
	env := map[string]string{"TOKEN": ref}
	var ext *secrets.ExternalError
	if err := st.UpdateEnvVars(ctx, "web", env); !errors.As(err, &ext) || ext.Ref != "ext://vault/prod#root" {
		t.Fatalf("a push bringing in an unapproved reference: %v", err)
	}

	stack := secrets.ExternalResource{Type: "stack", ID: "s1", EnvironmentID: "env-a"}
	as := func(user string) context.Context {
		return context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: user, Username: user})
	}
	if err := vault.ApproveExternalReferences(as("mallory"), stack, ref); !errors.As(err, &ext) {
		t.Fatalf("listing by someone without secrets.use on the source: %v", err)
	}
	if err := st.UpdateEnvVars(ctx, "web", env); !errors.As(err, &ext) {
		t.Fatalf("a refused listing still let the push in: %v", err)
	}

	if err := vault.ApproveExternalReferences(as("alice"), stack, ref); err != nil {
		t.Fatalf("listing by someone with secrets.use on the source: %v", err)
	}
	if err := st.UpdateEnvVars(ctx, "web", env); err != nil {
		t.Fatalf("a push bringing in the listed reference: %v", err)
	}
	saved, err := st.EnvVars(ctx, "web")
	if err != nil || saved["TOKEN"] != ref {
		t.Fatalf("saved = %v, %v", saved, err)
	}
}
