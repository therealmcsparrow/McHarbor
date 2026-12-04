// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "github.com/therealmcsparrow/mcharbor/core/plugin"

func intp(v int) *int { return &v }

// configSchema returns the channel fields; the keys carry the plugin's own i18n labels, and the
// English text is the fallback the host renders when the plugin form fails to load.
func configSchema() []plugin.ConfigFieldDecl {
	return []plugin.ConfigFieldDecl{
		{Key: "name", Type: "string", Label: "Channel name", LabelKey: "config.name.label", Required: true},
		{Key: "instance_url", Type: "string", Label: "Instance URL", LabelKey: "config.instance_url.label", Required: true, Placeholder: "https://eu1-smax.saas.microfocus.com", Help: "Base URL of the tenant host, https only, without /saw or /rest.", HelpKey: "config.instance_url.help"},
		{Key: "tenant_id", Type: "string", Label: "Tenant ID", LabelKey: "config.tenant_id.label", Required: true, Placeholder: "100000002", Help: "Numeric TENANTID shown in the browser URL after login.", HelpKey: "config.tenant_id.help"},
		{Key: "username", Type: "string", Label: "Integration user", LabelKey: "config.username.label", Required: true, Placeholder: "mcharbor.integration", Help: "Login of the integration user that is the Authorized User of the external system.", HelpKey: "config.username.help"},
		{Key: "password", Type: "secret", Label: "Password", LabelKey: "config.password.label", Required: true, Secret: true, Help: "Password of the integration user. Stored encrypted at rest.", HelpKey: "config.password.help"},
		{Key: "external_system", Type: "string", Label: "External system name", LabelKey: "config.external_system.label", Required: true, Placeholder: "McHarbor", Help: "Name of the External System record created under Integration Management.", HelpKey: "config.external_system.help"},
		{Key: "service_id", Type: "string", Label: "Service ID", LabelKey: "config.service_id.label", Required: true, Placeholder: "11639", Help: "Numeric ID of the actual service new incidents are registered for.", HelpKey: "config.service_id.help"},
		{Key: "default_assignment_group", Type: "string", Label: "Service desk group ID", LabelKey: "config.default_assignment_group.label", Help: "Optional numeric ID of the group set as ServiceDeskGroup on new incidents.", HelpKey: "config.default_assignment_group.help"},
		{Key: "completion_code", Type: "string", Label: "Completion code", LabelKey: "config.completion_code.label", Required: true, Placeholder: "NoFaultFound", Help: "CompletionCode value used when McHarbor resolves an incident; copy it from Studio.", HelpKey: "config.completion_code.help"},
		{Key: "resolve_phase", Type: "string", Label: "Resolve phase", LabelKey: "config.resolve_phase.label", Default: "Review", Placeholder: "Review", Help: "Review lets an agent confirm; Close finishes the incident immediately.", HelpKey: "config.resolve_phase.help"},
		{Key: "update_on_repeat", Type: "bool", Label: "Comment on repeat", LabelKey: "config.update_on_repeat.label", Default: true, Help: "Add a comment each time the alert fires again while the incident is open.", HelpKey: "config.update_on_repeat.help"},
		{Key: "poll_interval_minutes", Type: "int", Label: "Poll interval (minutes)", LabelKey: "config.poll_interval_minutes.label", Default: 5, Min: intp(0), Max: intp(60), Help: "0 disables polling (webhook only). 1 to 60, default 5.", HelpKey: "config.poll_interval_minutes.help"},
		{Key: "dedup_lookback_hours", Type: "int", Label: "Dedup lookback (hours)", LabelKey: "config.dedup_lookback_hours.label", Default: 24, Min: intp(1), Max: intp(168), Help: "How far back Open searches for an incident it may already have created. 1 to 168, default 24.", HelpKey: "config.dedup_lookback_hours.help"},
		{Key: "severity_map", Type: "string", Label: "Severity map (JSON)", LabelKey: "config.severity_map.label", Placeholder: `{"critical":{"ImpactScope":"Enterprise","Urgency":"TotalLossOfService"}}`, Help: "Optional override of ImpactScope and Urgency per severity.", HelpKey: "config.severity_map.help"},
	}
}
