// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// conditionSecretLeakFound fires once per open leak finding.
const conditionSecretLeakFound = "secret_leak_found" //nolint:gosec // G101: an alert condition key, not a credential

// leakFindings is the leak scan's findings reader, set when the alerts module mounts with the leak
// scan module present. Absent, the condition reports nothing.
var leakFindings atomic.Pointer[leakscanc.FindingsReader]

// setLeakFindings installs (or, with nil, removes) the findings reader.
func setLeakFindings(r leakscanc.FindingsReader) {
	if r == nil {
		leakFindings.Store(nil)
		return
	}
	leakFindings.Store(&r)
}

// leakFindingsDecl is the condition's declaration in the platform source.
func leakFindingsDecl() alerting.AlertConditionDecl {
	return alerting.AlertConditionDecl{
		Key:          conditionSecretLeakFound,
		DisplayName:  "Secret leak found",
		Description:  "The leak scan found a vault secret's value where it should not be: a compose file, an env var, a log or a build. Resolves when the finding is resolved or acknowledged.",
		Kind:         alerting.KindEvent,
		TargetKind:   alerting.TargetNone,
		PollInterval: platformPollInterval,
	}
}

// leakFindingsKeys are the template context keys of the condition.
var leakFindingsKeys = []TemplateContextKey{
	{Key: "class", Description: "leak, or old_value for a rotated-away version"},
	{Key: "kind", Description: "Where it was found: stack_env, compose, container_env, container_logs, build_logs or stored_logs"},
	{Key: "environment", Description: "Environment id of the finding"},
	{Key: "resource", Description: "Name of the stack, container or build"},
	{Key: "first_seen", Description: "When the finding was first seen (RFC 3339)"},
}

// secretLeaks reports one subject per open finding. A secret in a restricted folder is never
// named: those findings fold into one subject that carries a count and nothing else.
func (s *platformSource) secretLeaks(ctx context.Context) ([]alerting.AlertObservation, error) {
	ptr := leakFindings.Load()
	if ptr == nil {
		return nil, nil
	}
	open, err := (*ptr).OpenFindings(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing leak findings: %w", err)
	}
	out := make([]alerting.AlertObservation, 0, len(open))
	restricted := 0
	for _, f := range open {
		if f.Restricted {
			restricted++
			continue
		}
		out = append(out, alerting.AlertObservation{
			SubjectID:   f.ID,
			SubjectName: f.SecretName + " in " + f.ResourceName,
			Active:      true,
			ValueLabel:  f.Kind,
			Context: map[string]string{
				"class": f.Class, "kind": f.Kind, "environment": f.EnvironmentID,
				"resource": f.ResourceName, "first_seen": f.FirstSeen.UTC().Format(time.RFC3339),
			},
		})
	}
	if restricted > 0 {
		out = append(out, alerting.AlertObservation{
			SubjectID:   restrictedLeakSubjectID,
			SubjectName: fmt.Sprintf("%d leaks of secrets in restricted folders", restricted),
			Active:      true,
			ValueLabel:  fmt.Sprintf("%d findings", restricted),
			Context:     map[string]string{"class": "", "kind": "", "environment": "", "resource": "", "first_seen": ""},
		})
	}
	return out, nil
}

// restrictedLeakSubjectID is the one subject the restricted-folder leak summary fires under.
const restrictedLeakSubjectID = "secret-leaks-in-restricted-folders"
