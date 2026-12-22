// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// useByUser grants secrets.use to the listed users only, and every other key to everyone.
type useByUser map[string]bool

func (u useByUser) HasPermission(_ context.Context, userID, _ string, perm rbac.Permission) (bool, error) {
	if perm == "secrets.use" {
		return u[userID], nil
	}
	return true, nil
}

func as(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

// newVaultBuilds is a builds service over the real vault, with GIT_TOKEN and NPM_TOKEN scoped to
// the builder environment; "user" holds secrets.use, "nouse" does not.
func newVaultBuilds(t *testing.T) (*Service, *coresecrets.Service) {
	t.Helper()
	svc, database := newTestService(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('admin', 'admin', 'x')`); err != nil {
		t.Fatal(err)
	}
	vault := coresecrets.NewService(database, enc, useByUser{"user": true, "admin": true})
	env := "env-builder"
	for _, name := range []string{"GIT_TOKEN", "NPM_TOKEN", "OTHER_TOKEN"} {
		if _, _, err := vault.Create(context.Background(), "admin", env, coresecrets.CreateRequest{Name: name, Scope: coresecrets.ScopeEnvironment, EnvironmentID: &env, Value: "v-" + name}); err != nil {
			t.Fatal(err)
		}
	}
	svc.secrets = vaultSecretResolver{Service: vault}
	if _, err := svc.FlagBuilder(context.Background(), "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	return svc, vault
}

func TestDefinitionSaveNeedsSecretsUse(t *testing.T) {
	svc, vault := newVaultBuilds(t)
	_, err := svc.Create(as("nouse"), validInput(), "nouse", "nouse")
	var denied *coresecrets.ReferenceDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("a definition referencing secrets saved without secrets.use: %v", err)
	}
	if list, err := svc.store.ListDefinitions(context.Background()); err != nil || len(list) != 0 {
		t.Fatalf("a refused create left %d definitions (%v)", len(list), err)
	}

	d, err := svc.Create(as("user"), validInput(), "user", "user")
	if err != nil {
		t.Fatalf("create with secrets.use: %v", err)
	}
	got, err := vault.LinkedNames(context.Background(), "module", "builds:"+d.ID)
	want := map[string][]string{"gitToken": {"GIT_TOKEN"}, "buildArg:NPM_TOKEN": {"NPM_TOKEN"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("recorded %v (%v), want %v", got, err, want)
	}

	// Saving it unchanged needs nothing; pointing a build arg at another secret needs secrets.use.
	if _, err := svc.Update(as("nouse"), d.ID, validInput()); err != nil {
		t.Fatalf("an unchanged save was refused: %v", err)
	}
	in := validInput()
	in.BuildArgs["NPM_TOKEN"] = "${secret:OTHER_TOKEN}"
	if _, err := svc.Update(as("nouse"), d.ID, in); !errors.As(err, &denied) || denied.Field != "buildArg:NPM_TOKEN" {
		t.Fatalf("a changed reference saved without secrets.use: %v", err)
	}
}

func TestBuildResolvesOnlyRecordedReferences(t *testing.T) {
	svc, _ := newVaultBuilds(t)
	// The upgrade marker is stamped to the second; a slow setup (-race) must not push the definition past it.
	if _, err := svc.store.db.Exec(`UPDATE builds_secret_reference_seed SET created_at = datetime('now', '+1 hour') WHERE id = 'pending'`); err != nil {
		t.Fatal(err)
	}
	d, err := svc.store.CreateDefinition(context.Background(), validInput(), "admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// Before the upgrade seed has run, a stored reference is not refused for lacking a record.
	if got, err := svc.resolve(ctx, "${secret:NPM_TOKEN}", svc.runScope(ctx, d), "buildArg:NPM_TOKEN", &runLog{}); err != nil || got != "v-NPM_TOKEN" {
		t.Fatalf("before the seed = %q, %v", got, err)
	}

	logger := audit.NewLogger(svc.store.db, "")
	ran, err := svc.SeedSecretReferences(ctx, logger)
	if err != nil || !ran {
		t.Fatalf("seed = %v, %v", ran, err)
	}
	got, err := svc.resolve(ctx, "${secret:NPM_TOKEN}", svc.runScope(ctx, d), "buildArg:NPM_TOKEN", &runLog{})
	if err != nil || got != "v-NPM_TOKEN" {
		t.Fatalf("a seeded build arg = %q, %v", got, err)
	}
	if ran, err := svc.SeedSecretReferences(ctx, logger); err != nil || ran {
		t.Fatalf("a second seed ran: %v, %v", ran, err)
	}
	var audits int
	if err := svc.store.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'build.secret_references_seeded'`).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("seed audit rows = %d (%v), want one", audits, err)
	}

	// After it, a reference no save recorded is refused.
	in := validInput()
	in.Name = "later"
	later, err := svc.store.CreateDefinition(ctx, in, "admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.resolve(ctx, "${secret:NPM_TOKEN}", svc.runScope(ctx, later), "buildArg:NPM_TOKEN", &runLog{})
	var denied *coresecrets.ReferenceDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("an unrecorded build arg resolved after the seed: %v", err)
	}
}

// TestBuildOpenSeedEnforcesPostUpgradeDefinitions: while the seed is pending, a definition created
// after the upgrade only resolves what was recorded, and one from before resolves but never gets a
// link from that use.
func TestBuildOpenSeedEnforcesPostUpgradeDefinitions(t *testing.T) {
	svc, vault := newVaultBuilds(t)
	ctx := context.Background()
	d, err := svc.store.CreateDefinition(ctx, validInput(), "admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	upgrade := func(at string) {
		t.Helper()
		if _, err := svc.store.db.Exec(`UPDATE builds_secret_reference_seed SET created_at = ?`, at); err != nil {
			t.Fatal(err)
		}
		svc.refSeed = coresecrets.NewSeedGate(svc.store.db, secretRefSeedTable)
	}

	upgrade("2999-01-01 00:00:00")
	if _, err := svc.resolve(ctx, "${secret:NPM_TOKEN}", svc.runScope(ctx, d), "buildArg:NPM_TOKEN", &runLog{}); err != nil {
		t.Fatalf("a pre-upgrade definition while the seed is open: %v", err)
	}
	if got, err := vault.LinkedNames(ctx, "module", "builds:"+d.ID); err != nil || len(got) != 0 {
		t.Fatalf("an unchecked run created links: %v (%v)", got, err)
	}

	upgrade("2000-01-01 00:00:00")
	var denied *coresecrets.ReferenceDeniedError
	if _, err := svc.resolve(ctx, "${secret:NPM_TOKEN}", svc.runScope(ctx, d), "buildArg:NPM_TOKEN", &runLog{}); !errors.As(err, &denied) {
		t.Fatalf("a post-upgrade definition resolved an unrecorded reference: %v", err)
	}
}

// TestBuildSeedSkipsADefinitionWithCorruptJSONAndFinishes: a definition whose stored build_args is
// not JSON is audited as skipped, the seed finishes and the readable definitions after it are recorded.
func TestBuildSeedSkipsADefinitionWithCorruptJSONAndFinishes(t *testing.T) {
	svc, vault := newVaultBuilds(t)
	ctx := context.Background()
	var ids []string
	for _, name := range []string{"app-a", "app-b", "app-c"} {
		in := validInput()
		in.Name = name
		d, err := svc.store.CreateDefinition(ctx, in, "admin", "admin")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	// The ids sort by creation, so the corrupt one sits between two readable definitions.
	if _, err := svc.store.db.Exec(`UPDATE build_definitions SET build_args = '{not json' WHERE id = ?`, ids[1]); err != nil {
		t.Fatal(err)
	}
	ran, err := svc.SeedSecretReferences(ctx, audit.NewLogger(svc.store.db, ""))
	if err != nil || !ran || !svc.refSeed.Complete(ctx) {
		t.Fatalf("a corrupt definition stopped the seed: %v, %v", ran, err)
	}
	var skipped int
	if err := svc.store.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'build.secret_references_seed_skipped' AND entity_id = ?`, ids[1]).Scan(&skipped); err != nil || skipped != 1 {
		t.Fatalf("skip audit rows = %d (%v)", skipped, err)
	}
	for _, id := range []string{ids[0], ids[2]} {
		got, err := vault.LinkedNames(ctx, "module", "builds:"+id)
		if err != nil || len(got["buildArg:NPM_TOKEN"]) != 1 {
			t.Fatalf("definition %s seeded %v (%v)", id, got, err)
		}
	}
}

// TestBuildSeedPagesPastOnePage: the seed reads every definition, not the first page only.
func TestBuildSeedPagesPastOnePage(t *testing.T) {
	svc, vault := newVaultBuilds(t)
	ctx := context.Background()
	var ids []string
	for i := 0; i < seedPage+3; i++ {
		in := validInput()
		in.Name = fmt.Sprintf("app-%04d", i)
		d, err := svc.store.CreateDefinition(ctx, in, "admin", "admin")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	if ran, err := svc.SeedSecretReferences(ctx, nil); err != nil || !ran {
		t.Fatalf("seed = %v, %v", ran, err)
	}
	for _, id := range []string{ids[0], ids[len(ids)-1]} {
		got, err := vault.LinkedNames(ctx, "module", "builds:"+id)
		if err != nil || len(got["buildArg:NPM_TOKEN"]) != 1 {
			t.Fatalf("definition %s seeded %v (%v)", id, got, err)
		}
	}
}
