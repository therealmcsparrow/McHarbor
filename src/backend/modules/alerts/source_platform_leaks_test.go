// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"strings"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

type fakeFindings []leakscanc.Finding

func (f fakeFindings) OpenFindings(context.Context) ([]leakscanc.Finding, error) { return f, nil }

func evaluateLeaks(t *testing.T) []alerting.AlertObservation {
	t.Helper()
	src := &platformSource{db: openAPIKeyAlertDB(t)}
	obs, err := src.Evaluate(context.Background(), alerting.EvaluateRequest{ConditionKey: conditionSecretLeakFound})
	if err != nil {
		t.Fatal(err)
	}
	return obs
}

// TestSecretLeakConditionAbsentReaderObservesNothing: without the leak scan module the condition
// is declared but reports no observation, and no error.
func TestSecretLeakConditionAbsentReaderObservesNothing(t *testing.T) {
	setLeakFindings(nil)
	if obs := evaluateLeaks(t); len(obs) != 0 {
		t.Fatalf("an absent reader produced %d observations", len(obs))
	}
}

// TestSecretLeakConditionNamesOnlyUnrestrictedSecrets: each open finding is a subject, and findings
// of secrets in restricted folders fold into one count that names no secret.
func TestSecretLeakConditionNamesOnlyUnrestrictedSecrets(t *testing.T) {
	t.Cleanup(func() { setLeakFindings(nil) })
	setLeakFindings(fakeFindings{
		{ID: "f1", SecretName: "DB_PASS", Class: "leak", Kind: leakscanc.KindStackEnv, EnvironmentID: "e1", ResourceName: "shop", FirstSeen: time.Now()},
		{ID: "f2", SecretName: "OPS_TOKEN", Class: "leak", Kind: leakscanc.KindBuildLogs, ResourceName: "web", Restricted: true},
		{ID: "f3", SecretName: "OPS_KEY", Class: "old_value", Kind: leakscanc.KindContainerLogs, ResourceName: "api", Restricted: true},
	})
	obs := evaluateLeaks(t)
	if len(obs) != 2 {
		t.Fatalf("observations = %+v", obs)
	}
	if obs[0].SubjectID != "f1" || obs[0].Context["kind"] != leakscanc.KindStackEnv || !strings.Contains(obs[0].SubjectName, "DB_PASS") {
		t.Errorf("first observation = %+v", obs[0])
	}
	for _, o := range obs {
		for _, name := range []string{"OPS_TOKEN", "OPS_KEY"} {
			if strings.Contains(o.SubjectName+o.ValueLabel, name) {
				t.Errorf("a restricted secret was named: %+v", o)
			}
		}
	}
	if obs[1].SubjectID != restrictedLeakSubjectID || !strings.HasPrefix(obs[1].SubjectName, "2 ") {
		t.Errorf("restricted summary = %+v", obs[1])
	}
}
