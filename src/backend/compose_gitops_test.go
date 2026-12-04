// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !no_gitops

package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"database/sql"
	"path/filepath"

	"github.com/therealmcsparrow/mcharbor/core/config"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/bootstrap"
	"github.com/therealmcsparrow/mcharbor/modules/gitops"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
)

func configSyncDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "cs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

// stackBackup is the GitOps backup over svc, built the way the wiring module builds it.
func stackBackup(database *sql.DB, dir string, enc *encryption.Service, svc *stacks.Service) gitopsConfigBackup {
	app := &router.AppDeps{DB: database, Encryption: enc, Config: &config.Config{DataDir: dir}}
	return gitopsConfigBackup{engine: bootstrap.NewStackConfigEngine(app, svc)}
}

func allowAllConfig(context.Context, string, string) (bool, error) { return true, nil }

func backupEngine(t *testing.T) (gitopsConfigBackup, *stacks.Service) {
	t.Helper()
	dir := t.TempDir()
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	database := configSyncDB(t)
	svc := stacks.NewService(database, nil, dir, enc)
	return stackBackup(database, dir, enc, svc), svc
}

// TestBackupExportNeverCarriesASecretValueAndRestoresAsANoOp: a sensitive variable is
// written as a ${secret:NAME} reference, and planning the exported files back against
// the same state finds nothing to change, so export -> restore is lossless.
func TestBackupExportNeverCarriesASecretValueAndRestoresAsANoOp(t *testing.T) {
	g, svc := backupEngine(t)
	ctx := context.Background()
	compose := "services:\n  db:\n    image: postgres:16\n"
	if _, err := svc.Create(ctx, stacks.CreateRequest{Name: "shop", Compose: compose,
		EnvVars: map[string]string{"PORT": "5432", "DB_PASSWORD": "hunter2-hunter2-9"}}); err != nil {
		t.Fatal(err)
	}
	files, err := g.ExportStacks(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "stacks/shop.yaml" {
		t.Fatalf("files = %+v", files)
	}
	body := string(files[0].Data)
	if strings.Contains(body, "hunter2") {
		t.Fatalf("a secret value reached the backup file:\n%s", body)
	}
	if !strings.Contains(body, "${secret:DB_PASSWORD}") || !strings.Contains(body, "5432") {
		t.Fatalf("want the reference and the plain value:\n%s", body)
	}
	plan, err := g.PlanConfig(ctx, files, false, allowAllConfig)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Steps []struct{ Action, Name string }
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Steps) != 0 {
		t.Fatalf("the restore plan of the unchanged state must be empty: %s", raw)
	}
}

// TestBackupRestoreRefusesAStalePlan: the apply re-plans and refuses a fingerprint
// that is not the reviewed one, with the module's own sentinel.
func TestBackupRestoreRefusesAStalePlan(t *testing.T) {
	g, _ := backupEngine(t)
	files := []gitops.ConfigFile{{Name: "stacks/new.yaml", Data: []byte("apiVersion: mcharbor.io/v1\nkind: Stack\nmetadata:\n  name: new\nspec:\n  compose: |\n    services: {}\n")}}
	if _, err := g.ApplyConfig(context.Background(), files, false, "not-the-fingerprint", allowAllConfig, func(gitops.ConfigApplyStep) {}); !errors.Is(err, gitops.ErrConfigStalePlan) {
		t.Fatalf("err = %v, want ErrConfigStalePlan", err)
	}
}

// TestBackupExportOfAScopedPlanCarriesOnlyThatEnvironmentsStacks: a plan scoped to one
// environment backs up that environment's stacks and none of another's.
func TestBackupExportOfAScopedPlanCarriesOnlyThatEnvironmentsStacks(t *testing.T) {
	dir := t.TempDir()
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	database := configSyncDB(t)
	svc := stacks.NewService(database, nil, dir, enc)
	g := stackBackup(database, dir, enc, svc)
	ctx := context.Background()
	for _, id := range []string{"env-a", "env-b"} {
		if _, err := database.ExecContext(ctx, `INSERT INTO environments (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	compose := "services:\n  db:\n    image: postgres:16\n"
	for name, env := range map[string]string{"alpha": "env-a", "beta": "env-b"} {
		env := env
		if _, err := svc.Create(ctx, stacks.CreateRequest{Name: name, Compose: compose, EnvironmentID: &env}); err != nil {
			t.Fatal(err)
		}
	}
	scoped, err := g.ExportStacks(ctx, "env-a")
	if err != nil || len(scoped) != 1 || scoped[0].Name != "stacks/alpha.yaml" {
		t.Fatalf("scoped export = %+v %v", scoped, err)
	}
	all, err := g.ExportStacks(ctx, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("unscoped export = %+v %v", all, err)
	}
}
