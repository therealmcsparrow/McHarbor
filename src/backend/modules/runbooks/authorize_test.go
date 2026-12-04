// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package runbooks

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestUnattendedStepsAskTheFullAuthorizerUnattended: a scheduled or alert-driven run has no
// request, so each step's check goes through the whole authorizer (overrides and ABAC
// policies included) marked Unattended, where a policy reading request.* fails closed.
func TestUnattendedStepsAskTheFullAuthorizerUnattended(t *testing.T) {
	f, authz := automatedFixture(t, []StepInput{
		{Kind: StepDiagnostic, Title: "Look at it", DiagnosticKey: "container.state", Required: true},
	}, PermRunbooksRun, rbac.PermContainersView)
	if _, err := f.svc.RunUnattended(context.Background(), f.runbook, TriggerSchedule, nil); err != nil {
		t.Fatalf("RunUnattended: %v", err)
	}
	if len(authz.asked) == 0 {
		t.Fatal("no permission check was made")
	}
	for _, req := range authz.asked {
		if !req.Unattended || req.Request != nil || req.UserID != principalID || req.EnvironmentID != "e1" {
			t.Fatalf("asked %+v, want an unattended, request-less question as the principal on e1", req)
		}
	}
}

// TestAttendedChecksCarryTheRequest: a person's step and an automated-runbook edit are asked
// with the request's facts, so a policy on request.* decides exactly as at the route gate.
func TestAttendedChecksCarryTheRequest(t *testing.T) {
	f := newFixture(t, []StepInput{
		{Kind: StepDiagnostic, Title: "Look at it", DiagnosticKey: "container.state", Required: true},
	}, PermRunbooksRun, rbac.PermContainersView)
	run := f.start(t)
	if _, err := f.svc.RecordStep(context.Background(), f.req(), run.ID, f.runbook.Steps[0].ID,
		StepInputResult{State: StateDone}, Operator{UserID: actor, Username: actorName}); err != nil {
		t.Fatalf("RecordStep: %v", err)
	}
	if len(f.authz.asked) == 0 {
		t.Fatal("no permission check was made")
	}
	for _, req := range f.authz.asked {
		if req.Unattended || req.Request == nil || req.UserID != actor {
			t.Fatalf("asked %+v, want the operator's question with the request attached", req)
		}
	}

	g, authz := automatedFixture(t, []StepInput{
		{Kind: StepDiagnostic, Title: "Look at it", DiagnosticKey: "container.state", Required: true},
	}, PermRunbooksAutomate)
	authz.asked = nil
	if err := g.svc.GuardAutomatedEdit(context.Background(), g.req(), g.runbook.ID, actor); err != nil {
		t.Fatalf("GuardAutomatedEdit: %v", err)
	}
	if len(authz.asked) != 1 || authz.asked[0].Request == nil || authz.asked[0].Unattended || authz.asked[0].Permission != PermRunbooksAutomate {
		t.Fatalf("asked %+v, want one runbooks.automate question with the request", authz.asked)
	}
}
