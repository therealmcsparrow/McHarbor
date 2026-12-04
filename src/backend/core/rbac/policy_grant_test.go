// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func rule(effect string, enabled bool, expr string, perms ...string) *PolicyRule {
	return &PolicyRule{Effect: effect, Enabled: enabled, Expression: expr, Priority: 10, Permissions: perms}
}

// TestAssessPolicyChangeNamesTheKeysAnAuthorMustHold pins the rule both the policy
// editor and the config-as-code import apply: which changes widen access, and which
// keys the author must hold for the change to go through at all.
func TestAssessPolicyChangeNamesTheKeysAnAuthorMustHold(t *testing.T) {
	cases := []struct {
		name          string
		action        string
		before, after *PolicyRule
		widens        bool
		keys          []Permission
	}{
		{"create an enabled allow", PolicyChangeCreate, nil, rule("allow", true, "x", "b.c", "a.b"), true, []Permission{"a.b", "b.c"}},
		{"create a disabled allow", PolicyChangeCreate, nil, rule("allow", false, "x", "a.b"), false, []Permission{"a.b"}},
		{"create an enabled deny", PolicyChangeCreate, nil, rule("deny", true, "x", "a.b"), false, nil},
		{"enable an allow", PolicyChangeUpdate, rule("allow", false, "x", "a.b"), rule("allow", true, "x", "a.b"), true, []Permission{"a.b"}},
		{"widen an allow's keys", PolicyChangeUpdate, rule("allow", true, "x", "a.b"), rule("allow", true, "x", "a.b", "c.d"), true, []Permission{"a.b", "c.d"}},
		{"disable an allow", PolicyChangeUpdate, rule("allow", true, "x", "a.b"), rule("allow", false, "x", "a.b"), false, []Permission{"a.b"}},
		{"enable a deny", PolicyChangeUpdate, rule("deny", false, "x", "a.b"), rule("deny", true, "x", "a.b"), false, []Permission{"a.b"}},
		{"disable a deny", PolicyChangeUpdate, rule("deny", true, "x", "a.b"), rule("deny", false, "x", "a.b"), true, []Permission{"a.b"}},
		{"description-only edit", PolicyChangeUpdate, rule("allow", true, "x", "a.b"), rule("allow", true, "x", " a.b "), false, nil},
		{"delete an allow", PolicyChangeDelete, rule("allow", true, "x", "a.b"), nil, false, nil},
		{"delete an enabled deny", PolicyChangeDelete, rule("deny", true, "x", "a.b"), nil, true, []Permission{"a.b"}},
		{"delete a disabled deny", PolicyChangeDelete, rule("deny", false, "x", "a.b"), nil, false, nil},
	}
	for _, c := range cases {
		widens, keys := AssessPolicyChange(c.action, c.before, c.after)
		if widens != c.widens || !reflect.DeepEqual(keys, c.keys) {
			t.Errorf("%s: got (%t, %v), want (%t, %v)", c.name, widens, keys, c.widens, c.keys)
		}
	}
}

// TestFirstUnheldPolicyKeyStopsAtTheFirstMissingKey guards the refusal the editor
// returns: it names the first key, in order, the author does not hold.
func TestFirstUnheldPolicyKeyStopsAtTheFirstMissingKey(t *testing.T) {
	held := map[Permission]bool{"a.b": true}
	holds := func(_ context.Context, p Permission) (bool, error) { return held[p], nil }
	got, err := FirstUnheldPolicyKey(context.Background(), []Permission{"a.b", "c.d", "e.f"}, holds)
	if err != nil || got != "c.d" {
		t.Fatalf("FirstUnheldPolicyKey = %q, %v; want c.d", got, err)
	}
	if got, err := FirstUnheldPolicyKey(context.Background(), []Permission{"a.b"}, holds); err != nil || got != "" {
		t.Fatalf("all held = %q, %v; want empty", got, err)
	}
	boom := errors.New("boom")
	if _, err := FirstUnheldPolicyKey(context.Background(), []Permission{"a.b"}, func(context.Context, Permission) (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Fatalf("lookup error = %v, want boom", err)
	}
}
