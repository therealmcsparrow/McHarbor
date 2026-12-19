// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestUsageOfListsTheSecretsOneResourceUses is the resource-side view: names, fields and
// staleness for one stack, nothing for its neighbour, and never a value.
func TestUsageOfListsTheSecretsOneResourceUses(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	env := "envAAA"
	a, _, err := svc.Create(ctx, "user1", env, CreateRequest{Name: "DB_PASSWORD", Scope: ScopeEnvironment, EnvironmentID: &env, Value: "plaintext-one"})
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "API_TOKEN", Scope: ScopeGlobal, Value: "plaintext-two"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Rotate(ctx, "user1", "", b.ID, RotateRequest{Value: "plaintext-three"}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []struct {
		secret, resource, field string
		version                 int
	}{{a.ID, "web", "DB_PASSWORD", 1}, {b.ID, "web", "API_TOKEN", 1}, {a.ID, "other", "DB_PASSWORD", 1}} {
		name, field := ref.resource, ref.field
		if err := svc.TouchReference(ctx, SecretReference{SecretID: ref.secret, ResourceType: "stack", ResourceID: ref.resource,
			ResourceName: &name, EnvironmentID: &env, Field: &field, AppliedVersion: ref.version}); err != nil {
			t.Fatal(err)
		}
	}

	usage, err := svc.UsageOf(ctx, "stack", "web", env)
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if len(usage) != 2 {
		t.Fatalf("usage = %+v, want 2 rows", usage)
	}
	byName := map[string]Usage{}
	for _, u := range usage {
		byName[u.Name] = u
	}
	if byName["API_TOKEN"].Stale != true || byName["API_TOKEN"].CurrentVersion != 2 {
		t.Errorf("API_TOKEN = %+v, want stale at version 2", byName["API_TOKEN"])
	}
	if byName["DB_PASSWORD"].Stale {
		t.Error("DB_PASSWORD runs the current version and is not stale")
	}
	raw, err := json.Marshal(usage)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "plaintext") {
		t.Fatalf("usage leaked a value: %s", raw)
	}
	other, err := svc.UsageOf(ctx, "stack", "web", "another-env")
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Fatalf("an environment filter must exclude other environments' references, got %+v", other)
	}
}

// TestUsageOfNullEnvironmentMatchesOnlyGlobalSecrets proves a reference recorded without an
// environment is not handed to whatever env= a caller names, unless its secret is global.
func TestUsageOfNullEnvironmentMatchesOnlyGlobalSecrets(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	env := "envAAA"
	scoped, _, err := svc.Create(ctx, "user1", env, CreateRequest{Name: "ENV_ONLY", Scope: ScopeEnvironment, EnvironmentID: &env, Value: "v"})
	if err != nil {
		t.Fatal(err)
	}
	global, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: "EVERYWHERE", Scope: ScopeGlobal, Value: "v"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{scoped.ID, global.ID} {
		name, field := "web", "X_"+id
		if err := svc.TouchReference(ctx, SecretReference{SecretID: id, ResourceType: "stack", ResourceID: "web",
			ResourceName: &name, Field: &field, AppliedVersion: 1}); err != nil {
			t.Fatal(err)
		}
	}
	usage, err := svc.UsageOf(ctx, "stack", "web", "some-other-env")
	if err != nil {
		t.Fatal(err)
	}
	if len(usage) != 1 || usage[0].Name != "EVERYWHERE" {
		t.Fatalf("usage = %+v, want only the global secret", usage)
	}
}

// TestValidUsageResourceType pins the allow-list the usage route accepts.
func TestValidUsageResourceType(t *testing.T) {
	for _, ok := range []string{"stack", "container", "workflow", "module", "link:registries"} {
		if !ValidUsageResourceType(ok) {
			t.Errorf("%q should be accepted", ok)
		}
	}
	for _, bad := range []string{"", "link:", "plugin", "Stack", "secrets", "link:a b"} {
		if ValidUsageResourceType(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}

// TestUnusedFilterAndBadge proves the unused rule: no references and not used for 90 days.
func TestUnusedFilterAndBadge(t *testing.T) {
	svc, db := newTestService(t, fakeAuthorizer{global: true})
	ctx := context.Background()
	mk := func(name string) *Secret {
		sec, _, err := svc.Create(ctx, "user1", "", CreateRequest{Name: name, Scope: ScopeGlobal, Value: "v"})
		if err != nil {
			t.Fatal(err)
		}
		return sec
	}
	idle, recent, referenced := mk("IDLE"), mk("RECENT"), mk("REFERENCED")
	old := time.Now().UTC().Add(-100 * 24 * time.Hour).Format(time.RFC3339)
	fresh := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if _, err := db.Exec("UPDATE secrets SET last_used_at = ? WHERE id = ?", old, idle.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE secrets SET last_used_at = ? WHERE id = ?", fresh, recent.ID); err != nil {
		t.Fatal(err)
	}
	seedReference(t, svc, referenced.ID, "stack", "web", "web", "X", 1)

	rows, total, err := svc.List(ctx, ListFilter{Unused: true}, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(rows) != 1 || rows[0].Name != "IDLE" || !rows[0].Unused {
		t.Fatalf("unused filter = %d %+v, want only IDLE", total, rows)
	}
	all, _, err := svc.List(ctx, ListFilter{}, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range all {
		if sec.Unused != (sec.Name == "IDLE") {
			t.Errorf("%s unused = %v", sec.Name, sec.Unused)
		}
	}
}
