// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "builds.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"env-builder", "env-host"} {
		if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatalf("seed environment: %v", err)
		}
	}
	return NewService(NewStore(database), nil, nil, nil, nil, t.TempDir(), nil), database
}

func validInput() DefinitionInput {
	return DefinitionInput{
		Name: "app", RepoURL: "https://git.example.com/team/app.git", Ref: "main",
		GitTokenRef: "${secret:GIT_TOKEN}", BuildArgs: map[string]string{"VERSION": "1", "NPM_TOKEN": "${secret:NPM_TOKEN}"},
		Platforms: []string{"linux/amd64"}, TagTemplates: []string{"latest", "{{short_commit}}"},
		Repository: "registry.example.com/team/app", Push: true, BuilderEnvironmentID: "env-builder",
		Schedule: "0 3 * * *", ScheduleEnabled: true,
	}
}

func TestStoreRefusesAnUnflaggedBuilder(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, validInput(), "u-admin", "admin"); !errors.Is(err, ErrNotBuilder) {
		t.Fatalf("an environment nobody flagged must not build, got %v", err)
	}
	in := validInput()
	in.BuilderEnvironmentID = "env-host"
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, in, "u-admin", "admin"); !errors.Is(err, ErrNotBuilder) {
		t.Fatalf("flagging one environment must not flag another, got %v", err)
	}
}

func TestStoreDefinitionRoundTripKeepsReferencesOnly(t *testing.T) {
	svc, database := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := svc.Get(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.GitTokenRef != "${secret:GIT_TOKEN}" || got.BuildArgs["NPM_TOKEN"] != "${secret:NPM_TOKEN}" {
		t.Fatalf("references did not round-trip: %+v", got)
	}
	if got.ContextPath != "." || got.DockerfilePath != "Dockerfile" || len(got.TagTemplates) != 2 || !got.ScheduleEnabled {
		t.Fatalf("defaults or fields lost: %+v", got)
	}
	if _, err := svc.Create(ctx, validInput(), "u-admin", "admin"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate name: got %v", err)
	}
	env, found, err := svc.store.DefinitionEnvironment(ctx, d.ID)
	if err != nil || !found || env != "env-builder" {
		t.Fatalf("definition environment = %q %v %v", env, found, err)
	}

	secret, err := svc.GenerateWebhookSecret(ctx, d.ID)
	if !errors.Is(err, ErrEncryptionMissing) || secret != "" {
		t.Fatalf("a webhook secret must never be stored without encryption, got %q %v", secret, err)
	}
	var stored string
	if err := database.QueryRow(`SELECT webhook_secret FROM build_definitions WHERE id = ?`, d.ID).Scan(&stored); err != nil || stored != "" {
		t.Fatalf("stored secret = %q %v", stored, err)
	}
}

func TestStoreRunsLogAndCancel(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := svc.store.definition(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.store.CreateRun(ctx, stored, TriggerManual, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != StatusQueued || run.EnvironmentID != "env-builder" || run.DefinitionName != "app" {
		t.Fatalf("queued run = %+v", run)
	}
	if err := svc.store.markRunning(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if cancelled, err := svc.store.saveProgress(ctx, run.ID, "step 1\n", "abc"); err != nil || cancelled {
		t.Fatalf("progress: %v %v", cancelled, err)
	}
	if err := svc.Cancel(ctx, run.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if cancelled, err := svc.store.saveProgress(ctx, run.ID, "step 1\nstep 2\n", "abc"); err != nil || !cancelled {
		t.Fatalf("a cancel must reach the progress writer, got %v %v", cancelled, err)
	}
	log, err := svc.store.RunLog(ctx, run.ID, len("step 1\n"))
	if err != nil || log.Text != "step 2\n" || log.Done {
		t.Fatalf("log from offset = %+v %v", log, err)
	}
	run.ImageRefs = []string{"registry.example.com/team/app:latest"}
	if err := svc.store.finishRun(ctx, run, StatusCancelled, "step 1\nstep 2\n", "the build was cancelled"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, run.ID); !errors.Is(err, ErrRunNotActive) {
		t.Fatalf("cancelling a finished run: got %v", err)
	}
	runs, total, err := svc.store.ListRuns(ctx, d.ID, 1, 25)
	if err != nil || total != 1 || runs[0].Status != StatusCancelled || runs[0].ImageRefs[0] != "registry.example.com/team/app:latest" {
		t.Fatalf("history = %+v %d %v", runs, total, err)
	}
	def, err := svc.Get(ctx, d.ID)
	if err != nil || def.LastStatus != StatusCancelled {
		t.Fatalf("last status = %+v %v", def, err)
	}

	if _, err := svc.Delete(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.store.Run(ctx, run.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting a definition must delete its history, got %v", err)
	}
}

func TestStoreFailsStaleRuns(t *testing.T) {
	svc, database := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := svc.store.definition(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.store.CreateRun(ctx, stored, TriggerSchedule, "system")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if _, err := database.Exec(`UPDATE build_runs SET status = 'running', updated_at = ? WHERE id = ?`, old, run.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.store.failStale(ctx, staleAfter); err != nil || n != 1 {
		t.Fatalf("failStale = %d %v", n, err)
	}
	got, err := svc.store.Run(ctx, run.ID)
	if err != nil || got.Status != StatusFailed || !strings.Contains(got.Error, "interrupted") {
		t.Fatalf("stale run = %+v %v", got, err)
	}
}

func TestCapLogKeepsTheTail(t *testing.T) {
	long := strings.Repeat("line\n", maxLogBytes/5+100) + "the error\n"
	got := capLog(long)
	if len(got) > maxLogBytes+64 || !strings.HasSuffix(got, "the error\n") || !strings.HasPrefix(got, "[earlier output truncated]") {
		t.Fatalf("capLog kept %d bytes", len(got))
	}
}
