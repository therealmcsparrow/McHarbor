// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"strings"
	"testing"
)

// TestPushRedeployGoesThroughTheDeployHub keeps a push redeploy on the path the deploy hooks, the
// deploy events, the loop guard and the wrong-environment refusal guard: the adapter must reuse the
// stacks module's own service (built with the hub) and redeploy through RedeployForBuild, which
// runs as the webhook-redeploy action. A second stacks.Service or a direct compose call would skip them.
func TestPushRedeployGoesThroughTheDeployHub(t *testing.T) {
	raw, err := os.ReadFile("compose_gitops.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	if !strings.Contains(src, "gitopsPushRedeployer{svc: stackSvc}") {
		t.Error("the push redeployer must be built over the stacks module's service (stacks.ServiceKey), which carries the deploy hub")
	}
	i := strings.Index(src, "func (p gitopsPushRedeployer) RedeployFromGit")
	if i < 0 {
		t.Fatal("RedeployFromGit not found in compose_gitops.go")
	}
	body := src[i:]
	if !strings.Contains(body, "p.svc.RedeployForBuild(ctx, envID, name)") {
		t.Error("RedeployFromGit must redeploy through RedeployForBuild so hooks, events and the loop guard apply")
	}
	// A stack that runs McHarbor is refused before anything is saved, and a hook refusal puts the
	// previous files back, so a refused redeploy leaves the stack as it was.
	self, save, restore := strings.Index(body, "TargetsMcHarbor("), strings.Index(body, "p.svc.Update("), strings.Index(body, "stacks.HookRefusal")
	if self < 0 || save < 0 || self > save {
		t.Error("RedeployFromGit must check TargetsMcHarbor before it saves the new files")
	}
	if restore < 0 || strings.Count(body, "p.svc.Update(") < 2 {
		t.Error("RedeployFromGit must put the previous files back when a before-deploy hook refuses")
	}
	for _, bypass := range []string{"p.svc.Up(", "UpdateManagedStack(", "ReinstallManagedStack(", "runDockerCompose"} {
		if strings.Contains(body, bypass) {
			t.Errorf("RedeployFromGit calls %s, which skips the deploy hooks", bypass)
		}
	}
}
