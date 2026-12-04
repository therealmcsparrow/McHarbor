// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"errors"
	"strings"
)

// ErrRuleInvalid wraps every reason NormalizeRuleInput refuses a rule.
var ErrRuleInvalid = errors.New("alert rule is invalid")

// NormalizeRuleInput applies the defaults and checks Create applies, so a rule
// imported from a file is judged like one saved from the editor and an
// exported rule re-imports as no change.
func NormalizeRuleInput(in CreateAlertInput) (CreateAlertInput, error) {
	if strings.TrimSpace(in.Name) == "" {
		return in, errors.Join(ErrRuleInvalid, errors.New("name is required"))
	}
	if in.Severity != "" && !validAlertSeverities[in.Severity] {
		return in, errors.Join(ErrRuleInvalid, errors.New("severity must be info, warning or critical"))
	}
	in.Severity = normalizeSeverity(in.Severity)
	decl, ok := registry.condition(in.SourceType, in.ConditionKey)
	if !ok {
		return in, errors.Join(ErrRuleInvalid, errAlertConditionUnknown)
	}
	in.Condition = applyConditionDefaults(in.Condition, decl)
	if err := validateCondition(in.Condition, decl); err != nil {
		return in, errors.Join(ErrRuleInvalid, err)
	}
	if !hasAlertDestination(in.Destinations, in.SendInApp) {
		return in, errors.Join(ErrRuleInvalid, errAlertDestinationRequired)
	}
	for i, d := range in.Destinations {
		if d.MinSeverity != "" && !validAlertSeverities[d.MinSeverity] {
			in.Destinations[i].MinSeverity = ""
		}
	}
	if in.EnvironmentIDs == nil {
		in.EnvironmentIDs = []string{}
	}
	return in, nil
}
