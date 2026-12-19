// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// approvingResolver stands in for the vault: it records what a stack save approves and a delete
// forgets, and refuses when told to, as the vault does for someone without secrets.use. The
// approval's own rules are tested through the real save path in the root package
// (TestAPushSavesAnExternalReferenceOnlyWithTheListingApproval).
type approvingResolver struct {
	refuse   bool
	approved []secrets.ExternalResource
	forgot   []string
}

func (a *approvingResolver) ResolveMap(_ context.Context, vars map[string]string, _ secrets.ResolveScope) (map[string]string, error) {
	return vars, nil
}

func (a *approvingResolver) ApproveExternalReferences(_ context.Context, res secrets.ExternalResource, values ...string) error {
	for _, v := range values {
		if len(secrets.ExternalReferences(v)) == 0 {
			continue
		}
		if a.refuse {
			return &secrets.ExternalError{Ref: v, Reason: secrets.ReasonDenied}
		}
		a.approved = append(a.approved, res)
	}
	return nil
}

func (a *approvingResolver) ForgetExternalApprovals(_ context.Context, resourceType, resourceID string) error {
	a.forgot = append(a.forgot, resourceType+"/"+resourceID)
	return nil
}

// TestStackCreateApprovesOnce: a create checks its references before anything is written and does
// not check them a second time when it stores the variables.
func TestStackCreateApprovesOnce(t *testing.T) {
	svc := newListTestService(t)
	vault := &approvingResolver{}
	svc.resolver = vault
	req := createReq("api")
	req.EnvVars = map[string]string{"TOKEN": "${secret:ext://bao/app/db#password}"}
	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(vault.approved) != 1 {
		t.Fatalf("approved %d times, want once", len(vault.approved))
	}
}

// TestStackEnvSaveApprovesAndDeleteForgets wires a stack's environment save to the vault's
// approval, keyed to the stack and its environment, and its deletion to dropping them.
func TestStackEnvSaveApprovesAndDeleteForgets(t *testing.T) {
	svc, _ := newResolverTestService(t)
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.Exec(`INSERT INTO environments (id, name) VALUES ('env-a', 'a')`); err != nil {
		t.Fatalf("seed environment: %v", err)
	}
	if _, err := svc.db.Exec(`INSERT INTO stacks (id, name, environment_id, project_path, compose_file, status, created_at, updated_at)
		VALUES ('s1', 'web', 'env-a', ?, 'docker-compose.yml', 'unknown', '2026-12-18T00:00:00Z', '2026-12-18T00:00:00Z')`,
		filepath.ToSlash(filepath.Join(dir, "web"))); err != nil {
		t.Fatalf("seed: %v", err)
	}
	vault := &approvingResolver{refuse: true}
	svc.resolver = vault
	env := map[string]string{"DB_PASSWORD": "${secret:ext://bao/app/db#password}", "PLAIN": "x"}

	if err := svc.UpdateEnvVars(ctx, "web", env); err == nil {
		t.Fatal("a save the vault refused must fail")
	}
	var stored int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM stack_environment_variables WHERE stack_id = 's1'`).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("a refused save must store nothing, got %d (%v)", stored, err)
	}

	vault.refuse = false
	if err := svc.UpdateEnvVars(ctx, "web", env); err != nil {
		t.Fatalf("save: %v", err)
	}
	want := secrets.ExternalResource{Type: "stack", ID: "s1", EnvironmentID: "env-a"}
	if len(vault.approved) != 1 || vault.approved[0] != want {
		t.Fatalf("approved %+v, want %+v", vault.approved, want)
	}

	if err := svc.Delete(ctx, "web", false); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(vault.forgot) != 1 || vault.forgot[0] != "stack/s1" {
		t.Fatalf("deleting must forget the stack's approvals, got %v", vault.forgot)
	}
}
