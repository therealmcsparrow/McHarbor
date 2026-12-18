// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// extVault resolves external references from a fixed map and says which environment each source
// belongs to, like the vault with the secrets module's fetcher registered.
type extVault struct {
	fakeVault
	sourceEnv map[string]string
	values    map[string]string
	fetches   map[string]int
}

func (v *extVault) ExternalSourceEnvironment(_ context.Context, name string) (string, bool, error) {
	ref, ok := secrets.ParseExternalRef(name)
	if !ok {
		return "", false, nil
	}
	env, found := v.sourceEnv[ref.Source]
	return env, found, nil
}

func (v *extVault) ResolveValue(ctx context.Context, value string, scope secrets.ResolveScope, field string) (string, error) {
	for _, name := range secrets.ExternalReferences(value) {
		v.fetches[name]++
		value = strings.ReplaceAll(value, "${secret:"+name+"}", v.values[name])
	}
	return v.fakeVault.ResolveValue(ctx, value, scope, field)
}

// approvals records what the build service approves and forgets, and refuses when told to, like
// the vault for someone without secrets.use on the source.
type approvals struct {
	fakeVault
	refuse   bool
	approved []secrets.ExternalResource
	forgot   []string
}

func (a *approvals) ApproveExternalReferences(_ context.Context, res secrets.ExternalResource, values ...string) error {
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

func (a *approvals) ForgetExternalApprovals(_ context.Context, resourceType, resourceID string) error {
	a.forgot = append(a.forgot, resourceType+"/"+resourceID)
	return nil
}

func externalInput() DefinitionInput {
	in := validInput()
	in.BuildArgs = map[string]string{"VERSION": "1", "DB": "${secret:ext://bao/app/db#password}"}
	return in
}

// TestDefinitionSaveApprovesExternalReferences wires save to the vault's approval: a refused
// approval leaves no definition behind, an accepted one is keyed to the definition and its builder
// environment, and deleting the definition forgets it.
func TestDefinitionSaveApprovesExternalReferences(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	vault := &approvals{refuse: true}
	svc.secrets = vault
	if _, err := svc.Create(ctx, externalInput(), "u-carol", "carol"); err == nil {
		t.Fatal("a create the vault refused must fail")
	}
	var left int
	if err := svc.store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM build_definitions`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("the refused definition must not remain, got %d (%v)", left, err)
	}

	vault.refuse = false
	d, err := svc.Create(ctx, externalInput(), "u-alice", "alice")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	want := secrets.ExternalResource{Type: "module", ID: "builds:" + d.ID, EnvironmentID: "env-builder"}
	if len(vault.approved) != 1 || vault.approved[0] != want {
		t.Fatalf("approved %+v, want %+v", vault.approved, want)
	}

	vault.refuse = true
	if _, err := svc.Update(ctx, d.ID, externalInput()); err == nil {
		t.Fatal("an update the vault refused must fail")
	}

	if _, err := svc.Delete(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if len(vault.forgot) != 1 || vault.forgot[0] != "module/builds:"+d.ID {
		t.Fatalf("deleting must forget the definition's approvals, got %v", vault.forgot)
	}
}

// TestBuildFetchesEachExternalValueOnce resolves an argument holding the same external reference
// twice and a vault name, and expects one fetch: a cache or live source is not asked twice.
func TestBuildFetchesEachExternalValueOnce(t *testing.T) {
	vault := newExtVault()
	vault.byEnv["env-builder"] = map[string]string{"USER": "app"}
	svc := &Service{secrets: vault}
	got, err := svc.resolve(context.Background(),
		"${secret:USER}:${secret:ext://bao/app/db#password}/${secret:ext://bao/app/db#password}",
		secrets.ResolveScope{EnvironmentID: "env-builder"}, "buildArg:DSN", &runLog{})
	if err != nil || got != "app:ext-s3cr3t-value/ext-s3cr3t-value" {
		t.Fatalf("resolve = %q, %v", got, err)
	}
	if n := vault.fetches["ext://bao/app/db#password"]; n != 1 {
		t.Fatalf("the external value was fetched %d times, want 1", n)
	}
}

func newExtVault() *extVault {
	return &extVault{
		fakeVault: fakeVault{byEnv: map[string]map[string]string{}},
		sourceEnv: map[string]string{"bao": "env-builder", "shared": ""},
		fetches:   map[string]int{},
		values: map[string]string{
			"ext://bao/app/db#password": "ext-s3cr3t-value",
			"ext://shared/app/db#token": "shared-value",
		},
	}
}

// TestBuildRefusesAnExternalSourceOutsideTheBuilderEnvironment holds external references to the
// same rule as vault names: an installation-wide source falls through like a global secret.
func TestBuildRefusesAnExternalSourceOutsideTheBuilderEnvironment(t *testing.T) {
	svc := &Service{secrets: newExtVault()}
	scope := secrets.ResolveScope{EnvironmentID: "env-builder"}
	if _, err := svc.resolve(context.Background(), "${secret:ext://shared/app/db#token}", scope, "buildArg:T", &runLog{}); !errors.Is(err, ErrSecretOutOfScope) {
		t.Fatalf("a global source must not resolve for a build, got %v", err)
	}
	got, err := svc.resolve(context.Background(), "${secret:ext://bao/app/db#password}", scope, "buildArg:P", &runLog{})
	if err != nil || got != "ext-s3cr3t-value" {
		t.Fatalf("an environment source must resolve, got %q, %v", got, err)
	}
}

// TestBuildMasksAnExternalValueInsideALongerString registers the external value itself, so a
// log line printing it alone is redacted even though the argument embedded it in a DSN.
func TestBuildMasksAnExternalValueInsideALongerString(t *testing.T) {
	svc := &Service{secrets: newExtVault()}
	logbuf := &runLog{}
	dsn, err := svc.resolve(context.Background(), "postgres://app:${secret:ext://bao/app/db#password}@db/app",
		secrets.ResolveScope{EnvironmentID: "env-builder"}, "buildArg:DSN", logbuf)
	if err != nil || !strings.Contains(dsn, "ext-s3cr3t-value") {
		t.Fatalf("resolve = %q, %v", dsn, err)
	}
	logbuf.printf("password alone: %s", "ext-s3cr3t-value")
	text, _ := logbuf.snapshot()
	if strings.Contains(text, "ext-s3cr3t-value") {
		t.Fatalf("the external value reached the log:\n%s", text)
	}
}
