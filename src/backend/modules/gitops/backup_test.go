// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
)

// fakeBackupDeps stands in for the config-as-code engine and the git module.
type fakeBackupDeps struct {
	mu      sync.Mutex
	url     string
	files   []ConfigFile
	planned []ConfigFile
	applied []ConfigFile

	exportEnv string
	planCan   ConfigAuthorizer
	applyCan  ConfigAuthorizer
}

func (f *fakeBackupDeps) ExportStacks(_ context.Context, envID string) ([]ConfigFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.exportEnv = envID
	return append([]ConfigFile(nil), f.files...), nil
}

func (f *fakeBackupDeps) PlanConfig(_ context.Context, files []ConfigFile, _ bool, can ConfigAuthorizer) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.planned, f.planCan = files, can
	return map[string]any{"fingerprint": "fp-1"}, nil
}

func (f *fakeBackupDeps) ApplyConfig(_ context.Context, files []ConfigFile, _ bool, fp string, can ConfigAuthorizer, _ func(ConfigApplyStep)) (*ConfigApplyOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applyCan = can
	if fp != "fp-1" {
		return nil, ErrConfigStalePlan
	}
	f.applied = files
	return &ConfigApplyOutcome{Applied: len(files)}, nil
}

func (f *fakeBackupDeps) RemoteAccess(context.Context, string) (string, gogitclient.AuthMethod, string, error) {
	return f.url, nil, "tok-secret-123", nil
}

func stackDoc(name, body string) ConfigFile {
	return ConfigFile{Name: "stacks/" + name + ".yaml", Data: []byte(body)}
}

func newBackupService(t *testing.T, remote string, prefix string) (*Service, *fakeBackupDeps, string) {
	t.Helper()
	database := newTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database,
		`INSERT INTO git_repos (id, name, url, branch, auth_type, created_at, updated_at) VALUES ('repo-b', 'repo-b', ?, 'master', 'token', ?, ?)`,
		remote, now, now)
	svc := NewService(database, nil)
	t.Cleanup(svc.Close)
	svc.SetDataDir(t.TempDir())
	deps := &fakeBackupDeps{url: remote, files: []ConfigFile{
		stackDoc("shop", "kind: Stack\nenv:\n  DB_PASSWORD: ${secret:DB_PASSWORD}\n"),
		stackDoc("blog", "kind: Stack\nenv:\n  PORT: \"80\"\n"),
	}}
	svc.AttachConfigBackupDeps(deps)
	plan, err := svc.SaveBackupPlan(context.Background(), "", "user-1", BackupPlanInput{
		Name: "nightly", RepoID: "repo-b", Branch: wbBranch, PathPrefix: prefix, Cron: "0 3 * * *",
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	return svc, deps, plan.ID
}

func emptyBare(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the git binary is needed for go-git's local file transport")
	}
	bare := t.TempDir()
	if _, err := gogit.PlainInit(bare, true); err != nil {
		t.Fatal(err)
	}
	return bare
}

// TestBackupRoundTripCommitsAndRestoresTheExactFiles: the first run creates the branch in an
// empty repository, the commit names the run, and the restore plan receives exactly
// the files that were exported.
func TestBackupRoundTripCommitsAndRestoresTheExactFiles(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, planID := newBackupService(t, bare, "")
	ctx := context.Background()

	run, err := svc.RunBackupPlan(ctx, planID, BackupTriggerManual, operator)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if run.Status != BackupRunSuccess || !run.Changed || run.Stacks != 2 {
		t.Fatalf("run = %+v", run)
	}
	if got := refOf(t, bare, wbBranch); got != run.Commit {
		t.Fatalf("branch at %s, run reported %s", got, run.Commit)
	}
	c := commitIn(t, bare, run.Commit)
	if !strings.HasPrefix(c.Message, backupMessagePrefix) || !strings.Contains(c.Message, run.ID) {
		t.Fatalf("message = %q, want the prefix and the run id", c.Message)
	}
	if c.Author.Name != operator.Name || c.Committer.Name != committerName {
		t.Fatalf("author %q committer %q", c.Author.Name, c.Committer.Name)
	}

	commits, err := svc.ListBackupCommits(ctx, planID)
	if err != nil || len(commits) != 1 || commits[0].SHA != run.Commit {
		t.Fatalf("commits = %+v, %v", commits, err)
	}
	preview, err := svc.PreviewBackupRestore(ctx, planID, run.Commit[:10], false, nil)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.Commit != run.Commit {
		t.Fatalf("preview commit = %s, want the full sha %s", preview.Commit, run.Commit)
	}
	if len(deps.planned) != len(deps.files) {
		t.Fatalf("planned %d files, exported %d", len(deps.planned), len(deps.files))
	}
	for _, want := range deps.files {
		found := false
		for _, got := range deps.planned {
			if got.Name == want.Name && string(got.Data) == string(want.Data) {
				found = true
			}
		}
		if !found {
			t.Fatalf("file %s did not survive the round trip: %+v", want.Name, deps.planned)
		}
	}

	if _, err := svc.ApplyBackupRestore(ctx, planID, BackupRestoreInput{Commit: run.Commit, Fingerprint: "stale"}, nil, nil); !errors.Is(err, ErrConfigStalePlan) {
		t.Fatalf("apply with a stale fingerprint: %v", err)
	}
	out, err := svc.ApplyBackupRestore(ctx, planID, BackupRestoreInput{Commit: run.Commit, Fingerprint: "fp-1"}, nil, nil)
	if err != nil || out.Applied != 2 {
		t.Fatalf("apply = %+v, %v", out, err)
	}
}

// TestBackupCommitsOnlyWhenSomethingChanged: an identical export leaves the branch alone
// and records an unchanged run; a changed one commits, and a removed stack leaves the repository.
func TestBackupCommitsOnlyWhenSomethingChanged(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, planID := newBackupService(t, bare, "ops/backup")
	ctx := context.Background()
	first, err := svc.RunBackupPlan(ctx, planID, BackupTriggerScheduled, WritebackAuthor{})
	if err != nil || !first.Changed {
		t.Fatalf("first run = %+v, %v", first, err)
	}
	if fileAt(t, bare, first.Commit, "ops/backup/stacks/shop.yaml") == "" {
		t.Fatal("the plan folder prefix was not honoured")
	}

	second, err := svc.RunBackupPlan(ctx, planID, BackupTriggerScheduled, WritebackAuthor{})
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != BackupRunUnchanged || second.Changed || refOf(t, bare, wbBranch) != first.Commit {
		t.Fatalf("an unchanged export must not commit: %+v, branch %s", second, refOf(t, bare, wbBranch))
	}

	deps.mu.Lock()
	deps.files = deps.files[:1]
	deps.mu.Unlock()
	third, err := svc.RunBackupPlan(ctx, planID, BackupTriggerManual, operator)
	if err != nil || !third.Changed {
		t.Fatalf("third run = %+v, %v", third, err)
	}
	if _, err := commitIn(t, bare, third.Commit).File("ops/backup/stacks/blog.yaml"); err == nil {
		t.Fatal("a removed stack stayed in the backup")
	}
	if _, err := commitIn(t, bare, third.Commit).File("ops/backup/stacks/shop.yaml"); err != nil {
		t.Fatalf("the kept stack vanished: %v", err)
	}
	plan, err := svc.BackupPlanByID(ctx, planID)
	if err != nil || plan.LastStatus != BackupRunSuccess || plan.LastCommit != third.Commit || plan.NextRunAt == "" {
		t.Fatalf("plan summary = %+v, %v", plan, err)
	}
	runs, err := svc.ListBackupRuns(ctx, planID)
	if err != nil || len(runs) != 3 {
		t.Fatalf("runs = %d, %v", len(runs), err)
	}
}

// TestBackupRefusesAnUnsafeDocumentName: an export name that climbs out of the folder or
// names a .git entry is refused before anything is written or pushed.
func TestBackupRefusesAnUnsafeDocumentName(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, planID := newBackupService(t, bare, "")
	for _, name := range []string{"../escape.yaml", ".git/config", "stacks/../../x.yaml", `stacks\x.yaml`} {
		deps.mu.Lock()
		deps.files = []ConfigFile{{Name: name, Data: []byte("x: 1\n")}}
		deps.mu.Unlock()
		run, err := svc.RunBackupPlan(context.Background(), planID, BackupTriggerManual, operator)
		if !errors.Is(err, ErrWritebackUnsafePath) || run.Status != BackupRunFailed {
			t.Fatalf("%q: run = %+v, err = %v", name, run, err)
		}
	}
	if _, err := refOfErr(bare, wbBranch); err == nil {
		t.Fatal("an unsafe backup pushed a branch")
	}
}

func refOfErr(bare, branch string) (string, error) {
	repo, err := gogit.PlainOpen(bare)
	if err != nil {
		return "", err
	}
	iter, err := repo.Branches()
	if err != nil {
		return "", err
	}
	defer iter.Close()
	if ref, err := iter.Next(); err == nil && ref.Name().Short() == branch {
		return ref.Hash().String(), nil
	}
	return "", errors.New("no branch")
}

// TestBackupPlanValidation: a folder that names .git or climbs out, a bad branch and a bad
// schedule are refused at save time.
func TestBackupPlanValidation(t *testing.T) {
	bare := emptyBare(t)
	svc, _, _ := newBackupService(t, bare, "")
	bad := []BackupPlanInput{
		{Name: "a", RepoID: "repo-b", PathPrefix: ".git/hooks"},
		{Name: "a", RepoID: "repo-b", PathPrefix: "../up"},
		{Name: "a", RepoID: "repo-b", Branch: "+main"},
		{Name: "a", RepoID: "repo-b", Cron: "not a cron"},
		{Name: "", RepoID: "repo-b"},
	}
	for _, in := range bad {
		if _, err := svc.SaveBackupPlan(context.Background(), "", "u", in); !errors.Is(err, ErrBackupInvalid) {
			t.Fatalf("%+v: err = %v, want ErrBackupInvalid", in, err)
		}
	}
}

func addScopeEnvironment(t *testing.T, svc *Service, id string) {
	t.Helper()
	mustExec(t, svc.db, `INSERT INTO environments (id, name) VALUES (?, ?)`, id, id)
}

func saveScopedPlan(t *testing.T, svc *Service, remote, envID, user string) *BackupPlan {
	t.Helper()
	plan, err := svc.SaveBackupPlan(context.Background(), "", user, BackupPlanInput{
		Name: "scoped", RepoID: "repo-b", Branch: wbBranch, Cron: "0 3 * * *", EnvironmentID: envID,
	})
	if err != nil {
		t.Fatalf("scoped plan: %v", err)
	}
	return plan
}

func TestScopedBackupPlanKeepsItsEnvironmentAndRefusesToMoveOrWiden(t *testing.T) {
	bare := emptyBare(t)
	svc, _, unscopedID := newBackupService(t, bare, "")
	ctx := context.Background()
	addScopeEnvironment(t, svc, "env-a")
	addScopeEnvironment(t, svc, "env-b")

	if _, err := svc.SaveBackupPlan(ctx, "", "u1", BackupPlanInput{Name: "x", RepoID: "repo-b", EnvironmentID: "nope"}); !errors.Is(err, ErrBackupEnvNotFound) {
		t.Fatalf("an unknown environment: %v", err)
	}
	plan := saveScopedPlan(t, svc, bare, "env-a", "u1")
	if plan.EnvironmentID != "env-a" || plan.ScopeOwner != "u1" {
		t.Fatalf("plan = %+v", plan)
	}
	in := BackupPlanInput{Name: "renamed", RepoID: "repo-b", Branch: wbBranch}
	in.EnvironmentID = "env-b"
	if _, err := svc.SaveBackupPlan(ctx, plan.ID, "u2", in); !errors.Is(err, ErrBackupScopeImmutable) {
		t.Fatalf("moving a plan to another environment: %v", err)
	}
	if _, err := svc.SaveBackupPlan(ctx, unscopedID, "u2", in); !errors.Is(err, ErrBackupScopeImmutable) {
		t.Fatalf("narrowing or widening through an update: %v", err)
	}
	in.EnvironmentID = ""
	got, err := svc.SaveBackupPlan(ctx, plan.ID, "u2", in)
	if err != nil || got.EnvironmentID != "env-a" || got.ScopeOwner != "u2" || got.Name != "renamed" {
		t.Fatalf("an update without a scope keeps it and records the new owner: %+v %v", got, err)
	}
	envID, found, err := svc.BackupPlanEnvironment(ctx, plan.ID)
	if err != nil || !found || envID != "env-a" {
		t.Fatalf("resolver = %q %v %v", envID, found, err)
	}
	if envID, found, err := svc.BackupPlanEnvironment(ctx, unscopedID); err != nil || !found || envID != "" {
		t.Fatalf("an unscoped plan resolves to the global scope, got %q %v %v", envID, found, err)
	}
}

func TestScopedBackupRunExportsOnlyItsEnvironment(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, _ := newBackupService(t, bare, "")
	addScopeEnvironment(t, svc, "env-a")
	plan := saveScopedPlan(t, svc, bare, "env-a", "u1")
	if _, err := svc.RunBackupPlan(context.Background(), plan.ID, BackupTriggerManual, operator); err != nil {
		t.Fatal(err)
	}
	if deps.exportEnv != "env-a" {
		t.Fatalf("the export was asked for %q, want env-a", deps.exportEnv)
	}
}

func TestScheduledScopedRunIsRefusedWhenTheOwnerLostTheGrant(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, _ := newBackupService(t, bare, "")
	ctx := context.Background()
	addScopeEnvironment(t, svc, "env-a")
	plan := saveScopedPlan(t, svc, bare, "env-a", "owner-1")

	holds := true
	var asked [3]string
	svc.AttachBackupOwnerCheck(func(_ context.Context, userID, envID, perm string) (bool, error) {
		asked = [3]string{userID, envID, perm}
		return holds, nil
	})
	run, err := svc.RunBackupPlan(ctx, plan.ID, BackupTriggerScheduled, WritebackAuthor{})
	if err != nil || run.Status != BackupRunSuccess {
		t.Fatalf("with the grant the scheduled run goes ahead: %+v %v", run, err)
	}
	if asked != [3]string{"owner-1", "env-a", "backups.manage"} {
		t.Fatalf("the owner check asked %v", asked)
	}

	holds = false
	deps.exportEnv = "untouched"
	run, err = svc.RunBackupPlan(ctx, plan.ID, BackupTriggerScheduled, WritebackAuthor{})
	if !errors.Is(err, ErrBackupScopeOwnerLost) || run == nil || run.Status != BackupRunFailed || run.Error == "" {
		t.Fatalf("without the grant the run is skipped and recorded: %+v %v", run, err)
	}
	if deps.exportEnv != "untouched" {
		t.Fatal("a refused scheduled run still exported the stacks")
	}
	runs, err := svc.ListBackupRuns(ctx, plan.ID)
	if err != nil || len(runs) == 0 || runs[0].Status != BackupRunFailed {
		t.Fatalf("the refusal must be in the run history: %+v %v", runs, err)
	}
	if run, err := svc.RunBackupPlan(ctx, plan.ID, BackupTriggerManual, operator); err != nil || run.Status == BackupRunFailed {
		t.Fatalf("a manual run is gated by the route, not by the owner check: %+v %v", run, err)
	}
}

func TestScheduledScopedRunWithoutAnOwnerCheckIsRefused(t *testing.T) {
	bare := emptyBare(t)
	svc, _, _ := newBackupService(t, bare, "")
	addScopeEnvironment(t, svc, "env-a")
	plan := saveScopedPlan(t, svc, bare, "env-a", "owner-1")
	if _, err := svc.RunBackupPlan(context.Background(), plan.ID, BackupTriggerScheduled, WritebackAuthor{}); !errors.Is(err, ErrBackupScopeOwnerLost) {
		t.Fatalf("an unwired owner check must refuse, not run unchecked: %v", err)
	}
}

func TestScopedRestoreOnlyReachesItsEnvironment(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, _ := newBackupService(t, bare, "")
	ctx := context.Background()
	addScopeEnvironment(t, svc, "env-a")
	plan := saveScopedPlan(t, svc, bare, "env-a", "u1")
	run, err := svc.RunBackupPlan(ctx, plan.ID, BackupTriggerManual, operator)
	if err != nil {
		t.Fatal(err)
	}
	everything := func(context.Context, string, string) (bool, error) { return true, nil }
	if _, err := svc.PreviewBackupRestore(ctx, plan.ID, run.Commit, false, everything); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyBackupRestore(ctx, plan.ID, BackupRestoreInput{Commit: run.Commit, Fingerprint: "fp-1"}, everything, func(ConfigApplyStep) {}); err != nil {
		t.Fatal(err)
	}
	for name, can := range map[string]ConfigAuthorizer{"plan": deps.planCan, "apply": deps.applyCan} {
		for env, want := range map[string]bool{"env-a": true, "env-b": false, "": false} {
			got, err := can(ctx, env, "stacks.manage")
			if err != nil || got != want {
				t.Fatalf("%s: env %q allowed=%v want %v (%v)", name, env, got, want, err)
			}
		}
	}
}

func TestUnscopedRestoreKeepsTheCallersOwnAuthorizer(t *testing.T) {
	bare := emptyBare(t)
	svc, deps, planID := newBackupService(t, bare, "")
	ctx := context.Background()
	run, err := svc.RunBackupPlan(ctx, planID, BackupTriggerManual, operator)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PreviewBackupRestore(ctx, planID, run.Commit, false, func(_ context.Context, env, _ string) (bool, error) { return env == "", nil }); err != nil {
		t.Fatal(err)
	}
	if ok, err := deps.planCan(ctx, "", "stacks.manage"); err != nil || !ok {
		t.Fatal("an unscoped plan must not narrow the caller's global grant")
	}
	if ok, err := deps.planCan(ctx, "env-x", "stacks.manage"); err != nil || ok {
		t.Fatal("an unscoped plan must not widen the caller's grants")
	}
}
