// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"strings"
	"testing"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func TestStackDeployMatchesFiltersPhaseStackAndEnvironment(t *testing.T) {
	cases := []struct {
		name  string
		cfg   map[string]interface{}
		phase string
		stack string
		env   string
		want  bool
	}{
		{"empty config accepts any", map[string]interface{}{}, PhaseDeployed, "web", "e1", true},
		{"phase matches", map[string]interface{}{"phase": "failed"}, PhaseFailed, "web", "e1", true},
		{"phase differs", map[string]interface{}{"phase": "failed"}, PhaseDeployed, "web", "e1", false},
		{"stack exact", map[string]interface{}{"stack": "web"}, PhaseStarted, "web", "e1", true},
		{"stack other", map[string]interface{}{"stack": "web"}, PhaseStarted, "db", "e1", false},
		{"stack glob", map[string]interface{}{"stack": "web-*"}, PhaseStarted, "web-api", "e1", true},
		{"stack glob miss", map[string]interface{}{"stack": "web-*"}, PhaseStarted, "api", "e1", false},
		{"bad pattern never matches", map[string]interface{}{"stack": "["}, PhaseStarted, "web", "e1", false},
		{"environment differs", map[string]interface{}{"environment": "e2"}, PhaseStarted, "web", "e1", false},
		{"environment matches", map[string]interface{}{"environment": "e1"}, PhaseStarted, "web", "e1", true},
	}
	for _, c := range cases {
		if got := StackDeployMatches(c.cfg, c.phase, c.stack, c.env); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestDeployEventsFireTheMatchingTriggers: each of the three events starts only the workflows
// whose trigger node accepts its phase, stack and environment.
func TestDeployEventsFireTheMatchingTriggers(t *testing.T) {
	leader, _ := fwdCluster(t, quietFwdLogger())
	canvas := func(cfg string) string {
		return `{"nodes":[{"id":"t","action":"` + NodeStackDeploy + `","config":` + cfg + `}],"edges":[]}`
	}
	for id, cfg := range map[string]string{
		"wf-failed":  `{"phase":"failed"}`,
		"wf-any-web": `{"stack":"web"}`,
		"wf-other":   `{"stack":"db"}`,
		"wf-env2":    `{"environment":"e2"}`,
	} {
		if _, err := sharedDB(leader).Exec(`INSERT INTO workflows (id, name, status, canvas_data, created_at, updated_at)
			VALUES (?, ?, 'active', ?, '2026-09-30T00:00:00Z', '2026-09-30T00:00:00Z')`, id, id, canvas(cfg)); err != nil {
			t.Fatal(err)
		}
	}
	bus := hooks.NewBus()
	t.Cleanup(func() {
		if err := bus.Close(context.Background()); err != nil {
			t.Logf("closing the bus: %v", err)
		}
	})
	if err := SubscribeStackDeploy(bus, leader.ts, quietFwdLogger()); err != nil {
		t.Fatal(err)
	}
	d := stacksc.Deploy{StackID: "s1", StackName: "web", EnvironmentID: "e1", Action: stacksc.ActionUp}

	hooks.Publish(bus, stacksc.DeployedEvent, d)
	if got := collectRuns(leader, 300*time.Millisecond); strings.Join(got, ",") != "wf-any-web:t" {
		t.Fatalf("deployed must start only the web workflow, got %v", got)
	}
	hooks.Publish(bus, stacksc.DeployFailedEvent, d)
	got := collectRuns(leader, 300*time.Millisecond)
	if len(got) != 2 || !strings.Contains(strings.Join(got, ","), "wf-failed:t") || !strings.Contains(strings.Join(got, ","), "wf-any-web:t") {
		t.Fatalf("failed must start the failed and the web workflow, got %v", got)
	}
	hooks.Publish(bus, stacksc.DeployStartedEvent, d)
	if got := collectRuns(leader, 300*time.Millisecond); strings.Join(got, ",") != "wf-any-web:t" {
		t.Fatalf("started must start only the web workflow, got %v", got)
	}
}

func collectRuns(n *fwdNode, wait time.Duration) []string {
	var out []string
	deadline := time.After(wait)
	for {
		select {
		case r := <-n.runs:
			out = append(out, r)
		case <-deadline:
			return out
		}
	}
}

func TestStackDeployNodeIsOnTheHostFireList(t *testing.T) {
	if err := fireAllowed(FireSourceHost, NodeStackDeploy); err != nil {
		t.Fatalf("the host must be allowed to fire the deploy trigger: %v", err)
	}
	if err := fireAllowed("addon-demo", NodeStackDeploy); err == nil {
		t.Fatal("a plugin must not fire the host's deploy trigger")
	}
}
