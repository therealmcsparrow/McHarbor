// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"testing"
)

// TestUnattendedDecisionTreatsRequestAsUnknown pins the semantics chosen for a decision with
// no HTTP request behind it (an unattended config apply): request.* is unknown, not empty,
// so a deny that reads it applies without evaluation and is recorded, an allow that reads it
// never grants, and a policy that does not read it is evaluated as before.
func TestUnattendedDecisionTreatsRequestAsUnknown(t *testing.T) {
	database, svc, policyService := openAgreementDB(t)
	ctx := context.Background()
	perm := Permission("containers.manage")
	denies := countABACDenies(t, svc)

	cases := []struct {
		name, user string
		set        []agreementPolicy
		unattended bool
		want       bool
		recorded   int
	}{
		{"ip deny applies unattended", "carol", []agreementPolicy{{"deny", "", `request.ip == "203.0.113.9"`, 10}}, true, false, 1},
		{"ip deny does not match an empty request when attended", "carol", []agreementPolicy{{"deny", "", `request.ip == "203.0.113.9"`, 10}}, false, true, 0},
		{"request allow never grants unattended", "bob", []agreementPolicy{{"allow", "", `request.readOnly == false`, 10}}, true, false, 0},
		{"request-free deny is still evaluated", "carol", []agreementPolicy{{"deny", "", `user.username == "nobody"`, 10}}, true, true, 0},
		{"request-free allow still grants", "bob", []agreementPolicy{{"allow", "", `user.username == "bob"`, 10}}, true, true, 0},
		{"a string literal naming request is not a read", "carol", []agreementPolicy{{"deny", "", `user.username == "request"`, 10}}, true, true, 0},
	}
	for _, c := range cases {
		loadAgreementSet(t, database, "unattended", c.set)
		before := *denies
		req := AuthzRequest{UserID: c.user, Permission: perm, EnvironmentID: "env-dev", Unattended: c.unattended}
		ok, err := svc.AuthorizeContext(ctx, req)
		if err != nil || ok != c.want {
			t.Errorf("%s: Authorize = %v, %v; want %v", c.name, ok, err, c.want)
		}
		if got := *denies - before; got != c.recorded {
			t.Errorf("%s: %d ABAC denies recorded, want %d", c.name, got, c.recorded)
		}
		active, err := policyService.LoadActiveForPermission(ctx, string(perm))
		if err != nil {
			t.Fatal(err)
		}
		matched, allow := svc.policyDecision(ctx, req, false)
		picked := svc.explainMatchingPolicy(ctx, active, req)
		if (picked != nil) != matched || (picked != nil && (picked.Effect != "deny") != allow) {
			t.Errorf("%s: explain picked %v, gate matched=%v allow=%v", c.name, picked, matched, allow)
		}
	}
}

func TestReadsRequest(t *testing.T) {
	for expr, want := range map[string]bool{
		`request.ip == "10.0.0.1"`:      true,
		`request["apiKey"]`:             true,
		`JSON.stringify(request) != ""`: true,
		`user.username == "request"`:    false,
		`resource.labels.requester`:     false,
		`user.id == "a"`:                false,
		"`${request.path}` != \"\"":     true,
	} {
		if got := readsRequest(expr); got != want {
			t.Errorf("readsRequest(%q) = %v, want %v", expr, got, want)
		}
	}
}
