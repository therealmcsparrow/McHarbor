// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func revealApp(values, extra string) string {
	return `{"kind":"Application","spec":{"source":{"helm":{"values":"` + values + `","parameters":[` +
		`{"name":"replicaCount","value":"` + extra + `"},{"name":"db.password","value":"hunter2-` + extra + `"}]}},` +
		`"sources":[{"helm":{"valuesObject":{"replicas":"` + extra + `","db":{"password":"pw-` + extra + `","host":"h-` + extra + `"}}}}]}}`
}

// TestRevealShowsHelmValuesButMasksCredentialKeys: a reveal lists the changed Helm values and still
// hides any value under a password/token/secret/key name, in objects, parameters and values text.
func TestRevealShowsHelmValuesButMasksCredentialKeys(t *testing.T) {
	yamlOld := `replicas: 1\ndb:\n  password: oldpw\n  host: old-host\n`
	yamlNew := `replicas: 2\ndb:\n  password: newpw\n  host: new-host\n`
	release := func(v string) string {
		return `{"kind":"HelmRelease","spec":{"values":{"replicas":"` + v + `","apiToken":"tok-` + v + `"}}}`
	}
	items := []argoManagedResource{
		{Group: "argoproj.io", Kind: "Application", Name: "app", TargetState: revealApp(yamlNew, "new"), LiveState: revealApp(yamlOld, "old")},
		{Group: "helm.toolkit.fluxcd.io", Kind: "HelmRelease", Name: "rel", TargetState: release("new"), LiveState: release("old")},
	}
	out := manifestJSON(t, diffManaged(items, true))
	for _, shown := range []string{"new-host", "old-host", `replicas: 2`, `\"new\"`} {
		if !strings.Contains(out, shown) {
			t.Errorf("the reveal lost the value %q: %s", shown, out)
		}
	}
	for _, secret := range []string{"hunter2", "newpw", "oldpw", "pw-new", "pw-old", "tok-new", "tok-old"} {
		if strings.Contains(out, secret) {
			t.Errorf("the reveal exposes the credential %q: %s", secret, out)
		}
	}
	if hidden := manifestJSON(t, diffManaged(items, false)); strings.Contains(hidden, "new-host") {
		t.Errorf("the plain diff must still hide Helm values: %s", hidden)
	}
}

// TestRevealHidesUnparseableValuesWhole: a values document that is not YAML cannot be masked by key
// name, so it stays hidden.
func TestRevealHidesUnparseableValuesWhole(t *testing.T) {
	items := []argoManagedResource{{Group: "argoproj.io", Kind: "Application", Name: "app",
		TargetState: revealApp(`a: [unclosed\npassword: x`, "n"), LiveState: revealApp(`a: [unclosed\npassword: y`, "o")}}
	out := manifestJSON(t, diffManaged(items, true))
	if strings.Contains(out, "unclosed") || strings.Contains(out, "password: x") {
		t.Errorf("an unparseable values document was shown: %s", out)
	}
}

// TestRevealRouteIsAuditedAndTheGetNeverReveals: POST reveal shows values and writes one warning audit
// event naming the application; the view GET keeps hiding them.
func TestRevealRouteIsAuditedAndTheGetNeverReveals(t *testing.T) {
	g := newGitOpsHarness(t, []string{permGitOpsManage})
	if _, err := g.settings.put(context.Background(), g.cluster, ArgoSettingsInput{ServerURL: strp("https://argocd.example"), APIToken: strp("tok-argo-123")}); err != nil {
		t.Fatal(err)
	}
	g.argo.items = []argoManagedResource{{Group: "argoproj.io", Kind: "Application", Name: "app",
		TargetState: revealApp("a: 1", "new"), LiveState: revealApp("a: 2", "old")}}

	rec, _ := g.call(t, http.MethodGet, "/argo/argocd/shop/diff", nil)
	if strings.Contains(rec.Body.String(), "h-new") || len(g.audit.events) != 0 {
		t.Fatalf("the plain GET revealed values or audited: %s (%d events)", rec.Body.String(), len(g.audit.events))
	}
	rec, _ = g.call(t, http.MethodPost, "/argo/argocd/shop/diff/reveal", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "h-new") || strings.Contains(rec.Body.String(), "pw-new") {
		t.Fatalf("reveal = %d %s", rec.Code, rec.Body.String())
	}
	if len(g.audit.events) != 1 || g.audit.events[0].Action != auditArgoValuesRevealed || g.audit.events[0].Severity != "warning" {
		t.Fatalf("audit events = %+v", g.audit.events)
	}
}
