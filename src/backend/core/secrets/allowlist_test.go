// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestReferencesInSeesEveryForm(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"none", "image: nginx", nil},
		{"vault names in order without repeats", "${secret:B} ${secret:A} ${secret:B}", []string{"B", "A"}},
		// Compose turns $$ into $, so an "escaped" reference reaches the container as a live one.
		{"an escaped reference still counts", "$${secret:LIT} ${secret:LIVE}", []string{"LIT", "LIVE"}},
		{"an external reference is a reference", "${secret:ext://vault/db#password}", []string{"ext://vault/db#password"}},
		{"a malformed name is seen, so the gate refuses it", "${secret:lower}", []string{"lower"}},
		{"an unterminated reference is not one", "${secret:OPEN", nil},
		{"an empty reference is not one", "${secret:}", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReferencesIn(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ReferencesIn(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestCheckAllowedNamesTheFirstUnlistedReference(t *testing.T) {
	err := CheckAllowed("a=${secret:OK} b=${secret:NOPE}", []string{"OK"})
	var na *ErrNotAllowed
	if !errors.As(err, &na) || na.Name != "NOPE" {
		t.Fatalf("CheckAllowed = %v, want ErrNotAllowed naming NOPE", err)
	}
	if err := CheckAllowed("a=${secret:OK} b=${secret:OK}", []string{"OK"}); err != nil {
		t.Fatalf("listed references were refused: %v", err)
	}
	if err := CheckAllowed("$${secret:NOPE}", []string{"OK"}); err == nil {
		t.Fatal("an escaped reference passed, though compose would hand it to the container live")
	}
	if err := CheckAllowed("${secret:ext://src/p}", nil); err == nil {
		t.Fatal("an ext:// reference passed an empty list")
	}
}

func TestListableNameTakesVaultNamesAndExternalReferences(t *testing.T) {
	for _, ok := range []string{"DB_PASSWORD", "ext://vault/db", "ext://vault-1/kv/app/db#password", "ext://op/Vault/Item#field"} {
		if !ListableName(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	// One grammar with the resolver: an uppercase or dotted source, a `.`/`..` segment and a space
	// are refused here exactly as the resolver refuses them.
	for _, bad := range []string{"", "lower", "ext://", "ext://src", "ext://src/", "ext:///path", "ext://src/p#", "ext://src/p#a#b",
		"ext://src/${x}", "ext://s/p\nq", "ext://Vault/db", "ext://op.main/item", "ext://src/../db", "ext://src/a/./b", "ext://op/Vault Item#field"} {
		if ListableName(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestLinkedNamesReadsOnlyTheResourcesOwnRecords(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	db := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "d"})
	other := mustCreate(t, svc, CreateRequest{Name: "OTHER", Scope: ScopeGlobal, Value: "o"})
	if _, err := svc.ResolveValue(ctx, "${secret:DB}", ResolveScope{ResourceType: "container", ResourceID: "web"}, "PASSWORD"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveValue(ctx, "${secret:OTHER}", ResolveScope{ResourceType: "container", ResourceID: "api"}, "PASSWORD"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.LinkedNames(ctx, "container", "web", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string][]string{"PASSWORD": {"DB"}}) {
		t.Fatalf("LinkedNames = %v, want only web's own PASSWORD=DB (ids %s, %s)", got, db.ID, other.ID)
	}
}

func TestVisibleSecretFollowsResolvePrecedence(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	env, stack := "envAAA", "web"
	global := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeGlobal, Value: "g"})
	stackSec := mustCreate(t, svc, CreateRequest{Name: "DB", Scope: ScopeStack, EnvironmentID: &env, StackName: &stack, Value: "s"})
	ctx := context.Background()

	got, err := svc.VisibleSecret(ctx, "DB", env, stack)
	if err != nil || got == nil || got.ID != stackSec.ID {
		t.Fatalf("VisibleSecret for the stack = %+v, %v; want the stack-scoped secret", got, err)
	}
	got, err = svc.VisibleSecret(ctx, "DB", env, "other")
	if err != nil || got == nil || got.ID != global.ID {
		t.Fatalf("VisibleSecret for another stack = %+v, %v; want the global secret", got, err)
	}
	got, err = svc.VisibleSecret(ctx, "MISSING", env, stack)
	if err != nil || got != nil {
		t.Fatalf("VisibleSecret for a missing name = %+v, %v; want nil, nil", got, err)
	}
}
