// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// NormalizePolicyInput fills the defaults Create would and runs the handler's
// field checks, so a policy imported from a file is judged exactly like one
// typed into the form, and an exported policy re-imports as no change.
func NormalizePolicyInput(in CreatePolicyInput) (CreatePolicyInput, i18n.MsgCode, bool) {
	if in.Strategy == "" {
		in.Strategy = StrategyLatest
	}
	if in.Schedule == "" {
		in.Schedule = defaultPolicySchedule
	}
	if in.ContainerMatch == "" {
		in.ContainerMatch = "*"
	}
	if in.ImageMatch == "" {
		in.ImageMatch = "*"
	}
	if code, ok := validatePolicyFields(policyFields{
		schedule: &in.Schedule, strategy: &in.Strategy, minAge: &in.MinImageAgeHours, scanGate: &in.ScanGate,
		healthTimeout: &in.HealthTimeoutSeconds, settle: &in.SettleSeconds,
	}); !ok {
		return in, code, false
	}
	gates, err := normalizeGates(PolicyGates{
		MinImageAgeHours: in.MinImageAgeHours, ScanGate: in.ScanGate,
		HealthTimeoutSeconds: in.HealthTimeoutSeconds, SettleSeconds: in.SettleSeconds,
	})
	if err != nil {
		if code, ok := gateErrorCode(err); ok {
			return in, code, false
		}
		return in, ErrUpdateInvalidScanGate, false
	}
	in.MinImageAgeHours, in.ScanGate = gates.MinImageAgeHours, gates.ScanGate
	in.HealthTimeoutSeconds, in.SettleSeconds = gates.HealthTimeoutSeconds, gates.SettleSeconds
	if in.RollbackOnUnhealthy == nil {
		on := true
		in.RollbackOnUnhealthy = &on
	}
	return in, "", true
}
