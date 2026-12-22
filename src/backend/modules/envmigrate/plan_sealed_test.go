// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"strings"
	"testing"
)

const sealedStackVolume = "mcharbor-secrets-stkweb"

// withSealedVolume gives the stack's service a sealed secret volume as TPM mode creates it: labelled
// and bound into the sealed root through driver options.
func withSealedVolume(w *world, stack string) {
	svc := &w.stacks[stack].services[0]
	svc.Mounts = append(svc.Mounts, MountInfo{Type: "volume", Name: sealedStackVolume, Destination: "/run/secrets"})
	w.volumes["src"][sealedStackVolume] = &fakeVol{files: 1, bytes: 10, opts: true,
		labels: map[string]string{"mcharbor.secret-volume": "true", "mcharbor.secret-volume.owner": "stk-" + stack}}
}

// TestPlanLeavesSealedVolumesToTheTargetDeploy is final-review finding 3: a sealed volume is never
// copied (the copier refuses it after the source is stopped) nor checked as a driver volume (which
// blocks on a TPM host); it is left out with a note that the target deploy rematerialises it.
func TestPlanLeavesSealedVolumesToTheTargetDeploy(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data", "8080/tcp")
	withSealedVolume(w, "web")
	m := newFixture(t, w).plan(t, PlanRequest{})
	if m.Plan.Blocking() {
		t.Fatalf("a stack with a sealed volume blocks: %+v", m.Plan.Findings)
	}
	if len(m.Plan.Stacks) != 1 || len(m.Plan.Stacks[0].Volumes) != 1 || m.Plan.Stacks[0].Volumes[0].Name != "web_data" {
		t.Fatalf("plan volumes = %+v; want only web_data", m.Plan.Stacks)
	}
	found := false
	for _, f := range m.Plan.Findings {
		found = found || (f.Code == FindingSealedVolume && f.Severity == SeverityWarning && f.Subject == "web" && f.Detail == sealedStackVolume)
	}
	if !found {
		t.Fatalf("findings %+v lack the sealed-volume note", m.Plan.Findings)
	}
}

func TestRunNeverCopiesASealedVolume(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data", "8080/tcp")
	withSealedVolume(w, "web")
	f := newFixture(t, w)
	m := f.run(t, f.plan(t, PlanRequest{}))
	if m.Status != StatusDone {
		t.Fatalf("status = %s (%s); want done", m.Status, m.LastError)
	}
	for _, step := range w.log {
		if strings.Contains(step, sealedStackVolume) {
			t.Fatalf("the run touched the sealed volume: %q in %v", step, w.log)
		}
	}
}

// TestPlanDoesNotMoveAStandaloneSealedContainer: the container mover refuses a sealed volume and a
// standalone container has no deploy to rematerialise it, so the plan lists it as not moved.
func TestPlanDoesNotMoveAStandaloneSealedContainer(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{
		{ID: "v", Name: "vault-app", Image: "app:1", Labels: map[string]string{},
			Mounts: []MountInfo{{Type: "volume", Name: "mcharbor-secrets-v", Destination: "/run/secrets"}}},
		{ID: "e", Name: "plain", Image: "redis:7", Labels: map[string]string{}},
	}
	w.volumes["src"]["mcharbor-secrets-v"] = &fakeVol{files: 1, bytes: 10, opts: true, labels: map[string]string{}}
	m := newFixture(t, w).plan(t, PlanRequest{})
	reason := ""
	for _, n := range m.Plan.NotMoved {
		if n.Name == "vault-app" {
			reason = n.Reason
		}
	}
	if reason != NotMovedSealed {
		t.Fatalf("vault-app not moved because %q; want %q (plan %+v)", reason, NotMovedSealed, m.Plan.NotMoved)
	}
	if m.Plan.Blocking() || len(m.Plan.Containers) != 1 || m.Plan.Containers[0].Name != "plain" {
		t.Fatalf("containers %+v findings %+v; want only plain and nothing blocking", m.Plan.Containers, m.Plan.Findings)
	}
}
