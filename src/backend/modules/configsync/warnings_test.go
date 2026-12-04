// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

type fakeEnvs []string

func (f fakeEnvs) EnvironmentIDs(context.Context) ([]string, error) { return f, nil }

type fakeSecrets struct {
	have  map[string]bool
	calls []string
}

func (f *fakeSecrets) SecretVisible(_ context.Context, name, env, stack string) (bool, error) {
	f.calls = append(f.calls, name+"@"+env+"/"+stack)
	return f.have[name], nil
}

// stackLike is a fake kind that carries references and resolves at a stack scope.
type stackLike struct{ *fakeKind }

func (stackLike) SecretStack(name string) string { return name }

// envScoped holds perm only on the named environment.
func envScoped(env string, keys ...string) Authorizer {
	set := map[rbac.Permission]bool{}
	for _, k := range keys {
		set[rbac.Permission(k)] = true
	}
	return func(_ context.Context, envID string, p rbac.Permission) (bool, error) {
		return envID == env && set[p], nil
	}
}

// envKind is a fake whose Prepare resolves the document's "environment" spec field to an id.
type envKind struct{ *fakeKind }

func (envKind) Prepare(_ context.Context, _ string, spec map[string]any) (Prepared, error) {
	env, _ := spec["environment"].(string)
	return Prepared{Spec: spec, EnvironmentID: env}, nil
}

func TestEnvScopedCallerCreatesTheFirstResourceOnAnEmptyEnvironment(t *testing.T) {
	stacks := envKind{newFakeKind("Stack", "stacks")}
	svc := NewService(stacks)
	svc.SetOptions(Options{Environments: fakeEnvs{"envA", "envB"}})
	can := envScoped("envA", "stacks.view", "stacks.manage")
	docs := []Doc{doc("Stack", "web", map[string]any{"environment": "envA"})}
	plan, err := svc.Plan(context.Background(), docs, false, can)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.SkippedKinds) != 0 || len(plan.Steps) != 1 || !plan.Steps[0].Allowed {
		t.Fatalf("an env-scoped holder must plan and may create on their environment: %+v", plan)
	}
	res, err := svc.Apply(context.Background(), docs, false, plan.Fingerprint, can, nil)
	if err != nil || res.Applied != 1 {
		t.Fatalf("first stack must apply: %+v %v", res, err)
	}
}

func TestEnvScopedCallerIsRefusedOnAnotherEnvironment(t *testing.T) {
	stacks := envKind{newFakeKind("Stack", "stacks")}
	svc := NewService(stacks)
	svc.SetOptions(Options{Environments: fakeEnvs{"envA", "envB"}})
	can := envScoped("envA", "stacks.view", "stacks.manage")
	docs := []Doc{doc("Stack", "web", map[string]any{"environment": "envB"})}
	plan, err := svc.Plan(context.Background(), docs, false, can)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || plan.Steps[0].Allowed || plan.Steps[0].Permission != "stacks.manage" {
		t.Fatalf("a grant on A must not reach B: %+v", plan.Steps)
	}
	res, err := svc.Apply(context.Background(), docs, false, plan.Fingerprint, can, nil)
	if err != nil || res.Applied != 0 || res.Skipped != 1 || len(stacks.applied) != 0 {
		t.Fatalf("the step on B must be skipped: %+v %v", res, err)
	}
}

func TestNoEnvironmentGrantStillSkipsTheKind(t *testing.T) {
	stacks := envKind{newFakeKind("Stack", "stacks")}
	svc := NewService(stacks)
	svc.SetOptions(Options{Environments: fakeEnvs{"envA"}})
	plan, err := svc.Plan(context.Background(), []Doc{doc("Stack", "web", map[string]any{"environment": "envA"})}, false, envScoped("envA"))
	if err != nil || len(plan.SkippedKinds) != 1 || len(plan.Steps) != 0 {
		t.Fatalf("no grant anywhere must skip the kind: %+v %v", plan, err)
	}
}

func TestPlanWarnsForAMissingSecretReference(t *testing.T) {
	k := stackLike{newFakeKind("Stack", "stacks")}
	vault := &fakeSecrets{have: map[string]bool{"DB_PASS": true}}
	svc := NewService(k)
	svc.SetOptions(Options{Secrets: vault})
	spec := map[string]any{
		"compose": "image: x\npassword: ${secret:API_KEY}\nescaped: $${secret:ESCAPED}",
		"env":     map[string]any{"DB": "${secret:DB_PASS}", "TOKEN": "${secret:API_KEY}"},
	}
	plan, err := svc.Plan(context.Background(), []Doc{doc("Stack", "web", spec)}, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Warnings) != 1 {
		t.Fatalf("want one warning for API_KEY only: %+v", plan.Warnings)
	}
	w := plan.Warnings[0]
	if w.Code != WarningSecretMissing || w.Secret != "API_KEY" || w.Kind != "Stack" || w.Name != "web" || w.Field != "compose" {
		t.Fatalf("unexpected warning %+v", w)
	}
	if len(plan.Steps) != 1 || plan.Summary.Invalid != 0 {
		t.Fatalf("a missing secret must not block the plan: %+v", plan)
	}
	if _, err := svc.Apply(context.Background(), []Doc{doc("Stack", "web", spec)}, false, plan.Fingerprint, allowAll, nil); err != nil {
		t.Fatalf("a warning must not block apply: %v", err)
	}
}

func TestPlanWithoutACheckerHasNoWarnings(t *testing.T) {
	k := stackLike{newFakeKind("Stack", "stacks")}
	svc := NewService(k)
	plan, err := svc.Plan(context.Background(), []Doc{doc("Stack", "web", map[string]any{"compose": "${secret:X}"})}, false, allowAll)
	if err != nil || len(plan.Warnings) != 0 {
		t.Fatalf("%+v %v", plan.Warnings, err)
	}
}
