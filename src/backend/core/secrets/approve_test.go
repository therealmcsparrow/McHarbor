// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// canUse grants secrets.use at the global scope; cannotUse grants it nowhere (links_test.go's fake).
func canUse() *useAuthorizer    { return &useAuthorizer{allowed: map[string]bool{"": true}} }
func cannotUse() *useAuthorizer { return &useAuthorizer{} }

func signedIn(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: id, Username: id})
}

func stackLinks(ctx context.Context, t *testing.T, svc *Service) map[string][]string {
	t.Helper()
	got, err := svc.LinkedNames(ctx, "stack", "stk1")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

var stackTarget = ReferenceTarget{Type: "stack", ID: "stk1", EnvironmentID: "envAAA", StackName: "web"}

func TestApproveReferencesRefusesWithoutAUser(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	err := svc.ApproveReferences(context.Background(), stackTarget, map[string]string{"PASSWORD": "${secret:DB}"}, nil)
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) || denied.Field != "PASSWORD" || denied.Name != "DB" {
		t.Fatalf("ApproveReferences with no user = %v, want a denial naming PASSWORD and DB", err)
	}
}

func TestApproveReferencesRefusesWithoutSecretsUse(t *testing.T) {
	svc, _ := newTestService(t, cannotUse())
	mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	ctx := signedIn(context.Background(), "user1")
	err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"PASSWORD": "${secret:DB}"}, nil)
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("ApproveReferences without secrets.use = %v, want a denial", err)
	}
	if got := stackLinks(ctx, t, svc); len(got) != 0 {
		t.Fatalf("a refused save recorded %v", got)
	}
}

func TestApproveReferencesMissingAndSystemLookLikeDenied(t *testing.T) {
	svc, database := newTestService(t, canUse())
	sys := mustCreate(t, svc, CreateRequest{Name: "HOST", Scope: ScopeGlobal, Value: "h"})
	if _, err := database.Exec("UPDATE secrets SET system = 1 WHERE id = ?", sys.ID); err != nil {
		t.Fatal(err)
	}
	ctx := signedIn(context.Background(), "user1")
	for _, name := range []string{"MISSING", "HOST"} {
		err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"K": "${secret:" + name + "}"}, nil)
		var denied *ReferenceDeniedError
		if !errors.As(err, &denied) || denied.Error() != (&ReferenceDeniedError{Field: "K", Name: name}).Error() {
			t.Fatalf("%s: got %v, want the same denial a permission refusal gives", name, err)
		}
	}
}

func TestApproveReferencesRecordsWithSecretsUse(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	db := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	ctx, links := CollectLinks(signedIn(context.Background(), "user1"))
	if err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"PASSWORD": "pre-${secret:DB}", "PLAIN": "x"}, nil); err != nil {
		t.Fatalf("ApproveReferences = %v", err)
	}
	got, err := svc.LinkedNames(ctx, "stack", "stk1")
	if err != nil || !reflect.DeepEqual(got, map[string][]string{"PASSWORD": {"DB"}}) {
		t.Fatalf("LinkedNames = %v, %v; want PASSWORD=DB", got, err)
	}
	if links.String() != "secrets_linked=PASSWORD=DB" {
		t.Fatalf("collected links = %q", links.String())
	}
	if ok, err := svc.referenceRecorded(ctx, "stack", "stk1", "PASSWORD", db.ID); err != nil || !ok {
		t.Fatalf("the row does not carry the secret id (%v)", err)
	}
}

func TestApproveReferencesLinkedPassesWithoutPermission(t *testing.T) {
	svc, _ := newTestService(t, cannotUse())
	db := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	seedReference(t, svc, db.ID, "stack", "stk1", "web", "PASSWORD", 1)
	if err := svc.ApproveReferences(context.Background(), stackTarget, map[string]string{"PASSWORD": "${secret:DB}"}, nil); err != nil {
		t.Fatalf("a recorded link was refused: %v", err)
	}
	// The record is per field: the same name in another field is a new link.
	err := svc.ApproveReferences(context.Background(), stackTarget, map[string]string{"OTHER": "${secret:DB}"}, nil)
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("another field reused the record: %v", err)
	}
}

func TestApproveReferencesRefusesAShadowingSecret(t *testing.T) {
	svc, _ := newTestService(t, cannotUse())
	global := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "g"})
	seedReference(t, svc, global.ID, "stack", "stk1", "web", "PASSWORD", 1)
	env, stack := "envAAA", "web"
	mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeStack, EnvironmentID: &env, StackName: &stack, Value: "s"})
	err := svc.ApproveReferences(context.Background(), stackTarget, map[string]string{"PASSWORD": "${secret:DB}"}, nil)
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("a stack secret shadowing the recorded global one passed: %v", err)
	}
}

func TestApproveReferencesUnchangedValueIsANoOp(t *testing.T) {
	svc, _ := newTestService(t, cannotUse())
	mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	stored := map[string]string{"PASSWORD": "${secret:DB}"}
	ctx := signedIn(context.Background(), "user1")
	if err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"PASSWORD": "${secret:DB}", "NEW": "1"}, stored); err != nil {
		t.Fatalf("an unchanged stored value was refused: %v", err)
	}
	if got := stackLinks(ctx, t, svc); len(got) != 0 {
		t.Fatalf("an unchanged value without secrets.use was recorded: %v", got)
	}
	// A changed value is not covered by the stored map.
	err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"PASSWORD": "x${secret:DB}"}, stored)
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("a changed value passed as unchanged: %v", err)
	}
}

func TestApproveReferencesDelegatesExternal(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	caller := &fakeCaller{err: &ExternalError{Ref: "x", Reason: ReasonDenied}}
	withCaller(t, svc, caller)
	err := svc.ApproveReferences(signedIn(context.Background(), "user1"), stackTarget,
		map[string]string{"K": "${secret:ext://bao/app/db}"}, nil)
	var ext *ExternalError
	if !errors.As(err, &ext) || ext.Reason != ReasonDenied {
		t.Fatalf("an ext:// reference was not handed to its source's approval: %v", err)
	}
}

func TestApproveReferencesRecordsNothingWhenExternalRefuses(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	withCaller(t, svc, &fakeCaller{err: &ExternalError{Ref: "x", Reason: ReasonDenied}})
	ctx := signedIn(context.Background(), "user1")
	if err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"A": "${secret:DB}", "B": "${secret:ext://bao/app/db}"}, nil); err == nil {
		t.Fatal("the save passed")
	}
	if got := stackLinks(ctx, t, svc); len(got) != 0 {
		t.Fatalf("a refused save recorded %v", got)
	}
}

func TestLinkedOnlyResolveRefusesAnUnrecordedReference(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	db := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	ctx := context.Background()
	scope := ResolveScope{ResourceType: "stack", ResourceID: "stk1", LinkedOnly: true}
	_, err := svc.ResolveValue(ctx, "${secret:DB}", scope, "PASSWORD")
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) || denied.Name != "DB" || denied.Field != "PASSWORD" {
		t.Fatalf("an unrecorded reference resolved: %v", err)
	}
	seedReference(t, svc, db.ID, "stack", "stk1", "web", "PASSWORD", 1)
	got, err := svc.ResolveValue(ctx, "${secret:DB}", scope, "PASSWORD")
	if err != nil || got != "d" {
		t.Fatalf("a recorded reference = %q, %v", got, err)
	}
	// Without LinkedOnly the resolver keeps its old behaviour for every other caller.
	if _, err := svc.ResolveValue(ctx, "${secret:DB}", ResolveScope{ResourceType: "app", ResourceID: "a"}, "K"); err != nil {
		t.Fatalf("a plain resolve was refused: %v", err)
	}
}

func TestRecordExistingReferencesSkipsMissingNames(t *testing.T) {
	svc, _ := newTestService(t, cannotUse())
	mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	ctx := context.Background()
	got, err := svc.RecordExistingReferences(ctx, stackTarget, map[string]string{"A": "${secret:DB}", "B": "${secret:GONE}", "C": "${secret:ext://bao/x}"})
	if err != nil || !reflect.DeepEqual(got, []string{"A=DB"}) {
		t.Fatalf("RecordExistingReferences = %v, %v; want only A=DB", got, err)
	}
	again, err := svc.RecordExistingReferences(ctx, stackTarget, map[string]string{"A": "${secret:DB}"})
	// A second run finds everything recorded and reports nothing, so a rerun audits nothing.
	if err != nil || len(again) != 0 {
		t.Fatalf("second run = %v, %v, want nothing new", again, err)
	}
	linked := stackLinks(ctx, t, svc)
	if !reflect.DeepEqual(linked, map[string][]string{"A": {"DB"}}) {
		t.Fatalf("the second run duplicated or lost rows: %v", linked)
	}
}

// TestAnyEnvironmentRecordsWhatARunCanReach: a workflow node with no environment resolves in the
// run's environment, so the save checks and records the environment secret a run there would pick,
// not only a global one; the seed does the same.
func TestAnyEnvironmentRecordsWhatARunCanReach(t *testing.T) {
	svc, _ := newTestService(t, &useAuthorizer{allowed: map[string]bool{"envAAA": true}})
	env := "envAAA"
	sec := mustCreate(t, svc, CreateRequest{Name: "API", Scope: ScopeEnvironment, EnvironmentID: &env, Value: "e"})
	node := ReferenceTarget{Type: "workflow", ID: "wf1/n1", AnyEnvironment: true}
	run := ResolveScope{EnvironmentID: env, ResourceType: "workflow", ResourceID: "wf1/n1", LinkedOnly: true}
	ctx := signedIn(context.Background(), "user1")

	var denied *ReferenceDeniedError
	if err := svc.ApproveReferences(context.Background(), node, map[string]string{"token": "${secret:API}"}, nil); !errors.As(err, &denied) {
		t.Fatalf("no user: %v", err)
	}
	if err := svc.ApproveReferences(ctx, node, map[string]string{"token": "${secret:API}"}, nil); err != nil {
		t.Fatalf("a user with secrets.use on the environment: %v", err)
	}
	if got, err := svc.ResolveValue(context.Background(), "${secret:API}", run, "token"); err != nil || got != "e" {
		t.Fatalf("the run in envAAA = %q, %v", got, err)
	}

	seeded := ReferenceTarget{Type: "workflow", ID: "wf2/n1", AnyEnvironment: true}
	got, err := svc.RecordExistingReferences(context.Background(), seeded, map[string]string{"token": "${secret:API}"})
	if err != nil || len(got) != 1 {
		t.Fatalf("seed = %v, %v", got, err)
	}
	if ok, err := svc.referenceRecorded(context.Background(), "workflow", "wf2/n1", "token", sec.ID); err != nil || !ok {
		t.Fatalf("the seed did not record the environment secret (%v)", err)
	}
}

// TestPruneKeepsSaveTimeApprovals pins that a prune drops only rows of resources a prober reports
// gone: a workflow's or a build's recorded link has no prober, and a live stack's row stays.
func TestPruneKeepsSaveTimeApprovals(t *testing.T) {
	svc, _ := newTestService(t, canUse())
	db := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	seedReference(t, svc, db.ID, "workflow", "wf1/node-1", "wf1/node-1", "password", 0)
	seedReference(t, svc, db.ID, "module", "builds:b1", "b1", "buildArg:TOKEN", 0)
	seedReference(t, svc, db.ID, "stack", "stk1", "web", "PASSWORD", 0)
	seedReference(t, svc, db.ID, "stack", "stk-gone", "old", "PASSWORD", 0)
	reg := NewApplierRegistry()
	reg.Register("stack", &recordingApplier{gone: map[string]bool{"stk-gone": true}})
	pruned, err := svc.PruneReferences(context.Background(), reg, db.ID, nil)
	if err != nil || pruned != 1 {
		t.Fatalf("PruneReferences = %d, %v; want only the gone stack's row", pruned, err)
	}
	refs, err := svc.References(context.Background(), db.ID)
	if err != nil || len(refs) != 3 {
		t.Fatalf("%d references survive, want 3 (%v)", len(refs), err)
	}
}

// TestReferencesInProperty generates values from reference fragments, escapes and junk and checks
// that every well-formed vault name ApproveReferences will gate is one ReferencesIn reports, so no
// spelling of a reference slips past the save check.
func TestReferencesInProperty(t *testing.T) {
	frags := []string{"${secret:A}", "$${secret:B}", "$$${secret:C}", "${secret:lower}", "${secret:", "}", "${secret:ext://src/p}",
		"${secret:${secret:D}}", "x", " ", "$", "{", "${secret:E_1}"}
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 2000; i++ {
		var b strings.Builder
		for j := 0; j < 1+r.Intn(6); j++ {
			b.WriteString(frags[r.Intn(len(frags))])
		}
		value := b.String()
		seen := ReferencesIn(value)
		live, _ := parseReferences(value)
		for _, name := range live {
			found := false
			for _, s := range seen {
				if s == name {
					found = true
				}
			}
			if !found {
				t.Fatalf("value %q: the resolver resolves %s but ReferencesIn reports %v", value, name, seen)
			}
		}
	}
}
