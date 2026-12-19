// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"strings"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

func newRehomeFixture(t *testing.T) (stacksc.Rehomer, *Service, *secrets.Service) {
	t.Helper()
	svc, vault := newResolverTestService(t)
	if _, err := svc.db.Exec(`INSERT INTO environments (id, name) VALUES ('old', 'Old host'), ('new', 'New host')`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.Exec(`INSERT INTO stacks (id, name, environment_id, project_path, compose_file, status, created_at, updated_at)
		VALUES ('stk-web', 'web', 'old', '/tmp/web', 'docker-compose.yml', 'running', 'now', 'now'),
		       ('stk-db', 'db', 'new', '/tmp/db', 'docker-compose.yml', 'running', 'now', 'now')`); err != nil {
		t.Fatal(err)
	}
	return NewRehomer(svc), svc, vault
}

func stackEnv(t *testing.T, svc *Service, name string) string {
	t.Helper()
	var env string
	if err := svc.db.QueryRow(`SELECT environment_id FROM stacks WHERE name = ?`, name).Scan(&env); err != nil {
		t.Fatal(err)
	}
	return env
}

func TestMigratableStacksListsOnlyTheEnvironmentsStacks(t *testing.T) {
	r, _, _ := newRehomeFixture(t)
	got, err := r.MigratableStacks(context.Background(), "old")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "web" || got[0].ID != "stk-web" || got[0].Orchestrator == "" {
		t.Fatalf("MigratableStacks(old) = %+v; want only web", got)
	}
}

func TestRehomeMovesStackSecretsAndReferencesTogether(t *testing.T) {
	r, svc, vault := newRehomeFixture(t)
	ctx := context.Background()
	old, web := "old", "web"
	sec, _, err := vault.Create(ctx, "", "old", secrets.CreateRequest{Name: "PW", Scope: secrets.ScopeStack, EnvironmentID: &old, StackName: &web, Value: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.TouchReference(ctx, secrets.SecretReference{SecretID: sec.ID, ResourceType: "stack", ResourceID: "stk-web", EnvironmentID: &old}); err != nil {
		t.Fatal(err)
	}

	if err := r.Rehome(ctx, "web", "old", "new"); err != nil {
		t.Fatal(err)
	}
	if env := stackEnv(t, svc, "web"); env != "new" {
		t.Fatalf("stack env = %s; want new", env)
	}
	var secEnv, refEnv string
	if err := svc.db.QueryRow(`SELECT environment_id FROM secrets WHERE id = ?`, sec.ID).Scan(&secEnv); err != nil {
		t.Fatal(err)
	}
	if err := svc.db.QueryRow(`SELECT environment_id FROM secret_references WHERE resource_id = 'stk-web'`).Scan(&refEnv); err != nil {
		t.Fatal(err)
	}
	if secEnv != "new" || refEnv != "new" {
		t.Fatalf("secret env = %s, reference env = %s; both must follow the stack", secEnv, refEnv)
	}
	var id string
	if err := svc.db.QueryRow(`SELECT id FROM stacks WHERE name = 'web'`).Scan(&id); err != nil || id != "stk-web" {
		t.Fatalf("the stack id changed to %q (%v)", id, err)
	}

	if err := r.Rehome(ctx, "web", "old", "new"); !errors.Is(err, stacksc.ErrRehomeMismatch) {
		t.Fatalf("a stale rehome = %v; want ErrRehomeMismatch", err)
	}
}

func TestHoldRefusesDeployScaleSleepAndWakeUntilReleased(t *testing.T) {
	_, base, _ := newRehomeFixture(t)
	svc := NewService(base.db, nil, base.dataDir, base.enc, WithDeployHub(NewDeployHub()))
	r := NewRehomer(svc)
	ctx := context.Background()
	ran := 0
	deploy := func() *ComposeResult {
		return svc.runDeploy(ctx, deployTarget{StackID: "stk-web", Name: "web", EnvironmentID: "old", Action: stacksc.ActionUp},
			func(context.Context) *ComposeResult {
				ran++
				return &ComposeResult{Success: true}
			})
	}

	if err := r.Hold(ctx, "web", "mig-1"); err != nil {
		t.Fatal(err)
	}
	if err := r.Hold(ctx, "web", "mig-1"); !errors.Is(err, stacksc.ErrScaleBusy) {
		t.Fatalf("a second hold = %v; want ErrScaleBusy", err)
	}
	res := deploy()
	if res.HookRefusal == nil || res.HookRefusal.Code != ErrStackMigrating || ran != 0 {
		t.Fatalf("deploy of a held stack = %+v (ran %d); want refused with %s", res, ran, ErrStackMigrating)
	}
	if svc.hub.beginScale("stk-web") {
		t.Fatal("a scale, sleep or wake took a stack a migration holds")
	}
	if err := svc.busyError(ctx, "stk-web"); !errors.Is(err, stacksc.ErrStackMigrating) || !errors.Is(err, stacksc.ErrScaleBusy) {
		t.Fatalf("busyError = %v; want ErrStackMigrating joined with ErrScaleBusy", err)
	}

	r.Release(ctx, "web", "mig-1")
	r.Release(ctx, "web", "mig-1")
	if res := deploy(); !res.Success || ran != 1 {
		t.Fatalf("deploy after release = %+v (ran %d); want it to run", res, ran)
	}
	if !svc.hub.beginScale("stk-web") {
		t.Fatal("a scale was still refused after the release")
	}
	svc.hub.endScale("stk-web")
}

// TestAHoldOnOneNodeIsSeenByEveryNode is peer mode: two Services with their own hubs over one database.
func TestAHoldOnOneNodeIsSeenByEveryNode(t *testing.T) {
	_, base, _ := newRehomeFixture(t)
	nodeA := NewService(base.db, nil, base.dataDir, base.enc, WithDeployHub(NewDeployHub()))
	nodeB := NewService(base.db, nil, base.dataDir, base.enc, WithDeployHub(NewDeployHub()))
	ctx := context.Background()
	if err := NewRehomer(nodeA).Hold(ctx, "web", "mig-1"); err != nil {
		t.Fatal(err)
	}
	ran := false
	res := nodeB.runDeploy(ctx, deployTarget{StackID: "stk-web", Name: "web", EnvironmentID: "old", Action: stacksc.ActionUp},
		func(context.Context) *ComposeResult { ran = true; return &ComposeResult{Success: true} })
	if res.HookRefusal == nil || res.HookRefusal.Code != ErrStackMigrating || ran {
		t.Fatalf("a deploy on the other node = %+v (ran %v); want refused with %s", res, ran, ErrStackMigrating)
	}
	if err := nodeB.busyError(ctx, "stk-web"); !errors.Is(err, stacksc.ErrStackMigrating) {
		t.Fatalf("scale/sleep/wake refusal on the other node = %v; want ErrStackMigrating", err)
	}
	var ref *HookRefusal
	if err := nodeB.RestartStack(ctx, "old", "web"); !errors.As(err, &ref) || ref.Code != ErrStackMigrating {
		t.Fatalf("restart on the other node = %v; want refused with %s", err, ErrStackMigrating)
	}
	if err := NewRehomer(nodeB).Hold(ctx, "web", "mig-2"); !errors.Is(err, stacksc.ErrScaleBusy) {
		t.Fatalf("another migration's hold on the other node = %v; want ErrScaleBusy", err)
	}
	// The same migration resumed on another node after a restart takes its own hold back.
	if err := NewRehomer(nodeB).Hold(ctx, "web", "mig-1"); err != nil {
		t.Fatalf("re-hold by the same migration = %v", err)
	}
	NewRehomer(nodeB).Release(ctx, "web", "mig-1")
	NewRehomer(nodeA).Release(ctx, "web", "mig-1")
	if nodeB.migrating(ctx, "stk-web") {
		t.Fatal("the hold survived its release")
	}
}

func TestRestartFailsClosedWhenTheRecordCannotBeRead(t *testing.T) {
	_, svc, _ := newRehomeFixture(t)
	if err := svc.db.Close(); err != nil {
		t.Fatal(err)
	}
	err := svc.RestartStack(context.Background(), "old", "web")
	if err == nil || !strings.Contains(err.Error(), "checking stack web for a migration") {
		t.Fatalf("restart with an unreadable record = %v; want a refusal before anything restarts", err)
	}
}

func TestTheDataRootParticipantHonoursTheMigrationHold(t *testing.T) {
	_, base, _ := newRehomeFixture(t)
	svc := NewService(base.db, nil, base.dataDir, base.enc, WithDeployHub(NewDeployHub()))
	ctx := context.Background()
	if err := NewRehomer(svc).Hold(ctx, "web", "mig-1"); err != nil {
		t.Fatal(err)
	}
	p := NewDataRootParticipant(svc)
	w := dr.Workload{Kind: "stack", Ref: "stk-web", Name: "web"}
	for name, call := range map[string]func() error{
		"stop":    func() error { return p.Stop(ctx, "old", w) },
		"start":   func() error { return p.Start(ctx, "old", w) },
		"repoint": func() error { return p.Repoint(ctx, "old", w, "/srv/a", "/srv/b") },
	} {
		if err := call(); !errors.Is(err, stacksc.ErrStackMigrating) {
			t.Fatalf("data-root %s of a held stack = %v; want ErrStackMigrating", name, err)
		}
	}
}

// TestRestartRefusesTheStaleCopyAfterTheRecordMoved: once the record lives elsewhere, the containers
// of that name in the old environment are not restarted.
func TestRestartRefusesTheStaleCopyAfterTheRecordMoved(t *testing.T) {
	r, svc, _ := newRehomeFixture(t)
	ctx := context.Background()
	if err := r.Rehome(ctx, "web", "old", "new"); err != nil {
		t.Fatal(err)
	}
	var ref *HookRefusal
	if err := svc.RestartStack(ctx, "old", "web"); !errors.As(err, &ref) || ref.Code != ErrStackRecordElsewhere {
		t.Fatalf("restart of the stale copy = %v; want refused with %s", err, ErrStackRecordElsewhere)
	}
}

func TestRehomeIsAllOrNothing(t *testing.T) {
	r, svc, vault := newRehomeFixture(t)
	ctx := context.Background()
	web := "web"
	for _, env := range []string{"old", "new"} {
		env := env
		if _, _, err := vault.Create(ctx, "", env, secrets.CreateRequest{Name: "PW", Scope: secrets.ScopeStack, EnvironmentID: &env, StackName: &web, Value: env}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Rehome(ctx, "web", "old", "new"); !errors.Is(err, secrets.ErrDuplicate) {
		t.Fatalf("Rehome over a clashing stack secret = %v; want ErrDuplicate", err)
	}
	if env := stackEnv(t, svc, "web"); env != "old" {
		t.Fatalf("the stack row moved to %s although its secrets could not", env)
	}
}
