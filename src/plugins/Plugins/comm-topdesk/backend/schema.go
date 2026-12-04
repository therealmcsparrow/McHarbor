// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "github.com/therealmcsparrow/mcharbor/core/plugin"

func intp(v int) *int { return &v }

// configSchema returns the channel fields. Every searchlist value is a tenant-defined name, not
// an id, so a tenant's UUIDs never enter McHarbor config; only the operator group is an id
// because the API accepts no name for it.
func configSchema() []plugin.ConfigFieldDecl {
	return []plugin.ConfigFieldDecl{
		{Key: "name", Type: "string", Label: "Channel name", LabelKey: "config.name.label", Required: true, Placeholder: "TOPdesk incidents"},
		{Key: "instance_url", Type: "string", Label: "TOPdesk URL", LabelKey: "config.instance_url.label", Required: true, Placeholder: "https://example.topdesk.net", Help: "https only, without /tas.", HelpKey: "config.instance_url.help"},
		{Key: "login_name", Type: "string", Label: "API account login name", LabelKey: "config.login_name.label", Required: true, Placeholder: "mcharbor-api", Help: "Login name of the API account that owns the application token.", HelpKey: "config.login_name.help"},
		{Key: "application_token", Type: "secret", Label: "Application token", LabelKey: "config.application_token.label", Required: true, Secret: true, Help: "Stored encrypted at rest.", HelpKey: "config.application_token.help"},
		{Key: "caller_email", Type: "string", Label: "Caller e-mail", LabelKey: "config.caller_email.label", Placeholder: "noc@example.org", Help: "A person card with the Caller checkbox; blank uses the caller name as an unregistered caller.", HelpKey: "config.caller_email.help"},
		{Key: "caller_name", Type: "string", Label: "Caller name", LabelKey: "config.caller_name.label", Placeholder: "McHarbor", Help: "Used when no caller e-mail is set.", HelpKey: "config.caller_name.help"},
		{Key: "default_assignment_group", Type: "string", Label: "Operator group ID", LabelKey: "config.default_assignment_group.label", Help: "UUID of the operator group that receives the incidents.", HelpKey: "config.default_assignment_group.help"},
		{Key: "entry_type", Type: "string", Label: "Entry type name", LabelKey: "config.entry_type.label", Placeholder: "McHarbor"},
		{Key: "call_type", Type: "string", Label: "Call type name", LabelKey: "config.call_type.label"},
		{Key: "category", Type: "string", Label: "Category name", LabelKey: "config.category.label"},
		{Key: "subcategory", Type: "string", Label: "Subcategory name", LabelKey: "config.subcategory.label"},
		{Key: "closure_code", Type: "string", Label: "Closure code name", LabelKey: "config.closure_code.label", Help: "Set when McHarbor closes an incident after recovery.", HelpKey: "config.closure_code.help"},
		{Key: "resolved_status", Type: "string", Label: "Processing status on resolve", LabelKey: "config.resolved_status.label"},
		{Key: "reopen_status", Type: "string", Label: "Processing status on reopen", LabelKey: "config.reopen_status.label"},
		{Key: "ack_status", Type: "string", Label: "Processing status that means acknowledged", LabelKey: "config.ack_status.label", Help: "Optional.", HelpKey: "config.ack_status.help"},
		{Key: "action_invisible_for_caller", Type: "bool", Label: "Hide McHarbor actions from the caller", LabelKey: "config.action_invisible_for_caller.label", Default: true},
		{Key: "update_on_repeat", Type: "bool", Label: "Add an action on repeat firing", LabelKey: "config.update_on_repeat.label", Default: true},
		{Key: "reopen_window_minutes", Type: "int", Label: "Reopen window (minutes)", LabelKey: "config.reopen_window_minutes.label", Default: 0, Min: intp(0), Max: intp(1440), Help: "0 always opens a new incident.", HelpKey: "config.reopen_window_minutes.help"},
		{Key: "poll_interval_minutes", Type: "int", Label: "Poll interval (minutes)", LabelKey: "config.poll_interval_minutes.label", Default: 5, Min: intp(0), Max: intp(60), Help: "0 means action-sequence webhook only.", HelpKey: "config.poll_interval_minutes.help"},
		{Key: "severity_map", Type: "string", Label: "Severity map (JSON)", LabelKey: "config.severity_map.label", Placeholder: `{"critical":{"impact":"Organisation","urgency":"High","priority":"P1"}}`, Help: "Impact, urgency and priority names per severity.", HelpKey: "config.severity_map.help"},
	}
}
