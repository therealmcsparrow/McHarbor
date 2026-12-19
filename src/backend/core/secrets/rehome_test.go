// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func seedRehomeEnv(t *testing.T, database *sql.DB) {
	t.Helper()
	if _, err := database.Exec("INSERT INTO environments (id, name) VALUES ('envBBB', 'New host')"); err != nil {
		t.Fatal(err)
	}
}

func rehomeIn(t *testing.T, database *sql.DB, stackID, stack, from, to string) error {
	t.Helper()
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := RehomeStack(context.Background(), tx, stackID, stack, from, to); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			t.Fatal(rbErr)
		}
		return err
	}
	return tx.Commit()
}

func TestRehomeStackMovesStackSecretsAndReferencesOnly(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	seedRehomeEnv(t, database)
	ctx := context.Background()

	own, _, err := svc.Create(ctx, "user1", "envAAA", CreateRequest{Name: "DB_PASSWORD", Scope: ScopeStack, EnvironmentID: strPtr("envAAA"), StackName: strPtr("web"), Value: "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := svc.Create(ctx, "user1", "envAAA", CreateRequest{Name: "DB_PASSWORD", Scope: ScopeStack, EnvironmentID: strPtr("envAAA"), StackName: strPtr("blog"), Value: "other"})
	if err != nil {
		t.Fatal(err)
	}
	envWide, _, err := svc.Create(ctx, "user1", "envAAA", CreateRequest{Name: "SMTP", Scope: ScopeEnvironment, EnvironmentID: strPtr("envAAA"), Value: "mail"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []SecretReference{
		{SecretID: own.ID, ResourceType: "stack", ResourceID: "stk-web", EnvironmentID: strPtr("envAAA")},
		{SecretID: envWide.ID, ResourceType: "stack", ResourceID: "stk-blog", EnvironmentID: strPtr("envAAA")},
	} {
		if err := svc.TouchReference(ctx, ref); err != nil {
			t.Fatal(err)
		}
	}

	if err := rehomeIn(t, database, "stk-web", "web", "envAAA", "envBBB"); err != nil {
		t.Fatal(err)
	}

	var env, key string
	if err := database.QueryRow("SELECT environment_id, scope_key FROM secrets WHERE id = ?", own.ID).Scan(&env, &key); err != nil {
		t.Fatal(err)
	}
	stack, to := "web", "envBBB"
	if env != "envBBB" || key != ScopeKey("DB_PASSWORD", &to, &stack) {
		t.Fatalf("the stack secret was not rehomed: env=%s key matches=%v", env, key == ScopeKey("DB_PASSWORD", &to, &stack))
	}
	for id, want := range map[string]string{other.ID: "envAAA", envWide.ID: "envAAA"} {
		if err := database.QueryRow("SELECT environment_id FROM secrets WHERE id = ?", id).Scan(&env); err != nil {
			t.Fatal(err)
		}
		if env != want {
			t.Fatalf("secret %s moved to %s; only the rehomed stack's secrets move", id, env)
		}
	}
	var refEnv sql.NullString
	if err := database.QueryRow("SELECT environment_id FROM secret_references WHERE resource_id = 'stk-web'").Scan(&refEnv); err != nil {
		t.Fatal(err)
	}
	if refEnv.String != "envBBB" {
		t.Fatalf("the stack's reference stayed in %q", refEnv.String)
	}
	if err := database.QueryRow("SELECT environment_id FROM secret_references WHERE resource_id = 'stk-blog'").Scan(&refEnv); err != nil {
		t.Fatal(err)
	}
	if refEnv.String != "envAAA" {
		t.Fatalf("another stack's reference moved to %q", refEnv.String)
	}
}

func TestRehomeStackRefusesAStackSecretAlreadyAtTheTarget(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	seedRehomeEnv(t, database)
	ctx := context.Background()
	for _, env := range []string{"envAAA", "envBBB"} {
		if _, _, err := svc.Create(ctx, "user1", env, CreateRequest{Name: "TOKEN", Scope: ScopeStack, EnvironmentID: strPtr(env), StackName: strPtr("web"), Value: "v-" + env}); err != nil {
			t.Fatal(err)
		}
	}
	err := rehomeIn(t, database, "stk-web", "web", "envAAA", "envBBB")
	if !errors.Is(err, ErrDuplicate) {
		t.Fatalf("RehomeStack over an existing target secret = %v; want ErrDuplicate", err)
	}
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM secrets WHERE environment_id = 'envAAA'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("the source secret moved although the rehome failed (%d left)", n)
	}
}

func TestCopyToEnvironmentCopiesTheValueServerSide(t *testing.T) {
	svc, database := newTestService(t, fakeAuthorizer{global: true})
	seedRehomeEnv(t, database)
	ctx := context.Background()
	src, _, err := svc.Create(ctx, "user1", "envAAA", CreateRequest{Name: "SMTP", Scope: ScopeEnvironment, EnvironmentID: strPtr("envAAA"), Value: "mail-pass"})
	if err != nil {
		t.Fatal(err)
	}

	copied, err := svc.CopyToEnvironment(ctx, "user1", src.ID, "envBBB")
	if err != nil {
		t.Fatal(err)
	}
	if copied.ID == src.ID || copied.Name != "SMTP" || copied.EnvironmentID == nil || *copied.EnvironmentID != "envBBB" {
		t.Fatalf("copy = %+v; want a new SMTP secret in envBBB", copied)
	}
	value, err := svc.Reveal(ctx, copied.ID)
	if err != nil || value != "mail-pass" {
		t.Fatalf("copied value = %q, %v; want the source value", value, err)
	}
	if _, err := svc.CopyToEnvironment(ctx, "user1", src.ID, "envBBB"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("a second copy = %v; want ErrDuplicate", err)
	}

	global, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "G", Scope: ScopeGlobal, Value: "g"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CopyToEnvironment(ctx, "user1", global.ID, "envBBB"); !errors.Is(err, ErrScopeInvalid) {
		t.Fatalf("copying a global secret = %v; want ErrScopeInvalid", err)
	}
}
