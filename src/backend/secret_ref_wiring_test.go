// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestSavingServicesCheckSecretsUse keeps every stacks or workflows service that saves on behalf
// of a person wired to the RBAC service: one built without it refuses every new vault reference,
// even from someone who holds secrets.use. The behaviour of the wiring itself is covered by the
// stacks and workflows tests (WithPermissionChecker, SetSecretAuthorizer).
func TestSavingServicesCheckSecretsUse(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	compose := read("compose.go")
	i := strings.Index(compose, `wiring("ai_tools"`)
	if i < 0 {
		t.Fatal("the ai_tools wiring is gone from compose.go")
	}
	ai := compose[i:]
	if j := strings.Index(ai[1:], "wiring("); j > 0 {
		ai = ai[:j+1]
	}
	if !regexp.MustCompile(`Stacks:\s+stacks\.NewService\([^\n]*stacks\.WithPermissionChecker\(p\.rbacSvc\.DenyAware\(\)\)`).MatchString(ai) {
		t.Error("the AI tools' stacks service must be built WithPermissionChecker(p.rbacSvc.DenyAware())")
	}
	if !strings.Contains(ai, "aiWorkflows.SetSecretAuthorizer(p.rbacSvc.DenyAware())") || !regexp.MustCompile(`Workflows:\s+aiWorkflows,`).MatchString(ai) {
		t.Error("the AI tools' workflows service must have SetSecretAuthorizer(p.rbacSvc)")
	}
	if !strings.Contains(read("supply.go"), "stacks.NewAppInstaller(stacks.NewService(database, p.dockerPool, p.cfg.DataDir, enc, stacks.WithDeployHub(p.deployHub), stacks.WithPermissionChecker(p.rbacSvc.DenyAware())))") {
		t.Error("the App Store installer's stacks service must be built WithPermissionChecker(p.rbacSvc.DenyAware())")
	}
	cs := read("internal/bootstrap/configsync_kinds.go")
	if !strings.Contains(cs, "workflowSvc.SetSecretAuthorizer(app.RBACService.DenyAware())") || !regexp.MustCompile(`Workflows:\s+workflowSvc,`).MatchString(cs) {
		t.Error("config-as-code's workflows service must have SetSecretAuthorizer(app.RBACService.DenyAware())")
	}
}
