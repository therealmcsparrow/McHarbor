// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "github.com/therealmcsparrow/mcharbor/core/plugin"

func intp(v int) *int { return &v }

// configSchema returns the channel fields; mode and auth_type are plain strings the form renders
// as selects, because the schema has no enum type.
func configSchema() []plugin.ConfigFieldDecl {
	return []plugin.ConfigFieldDecl{
		{Key: "name", Type: "string", Label: "Channel name", LabelKey: "config.name.label", Required: true, Placeholder: "ServiceNow production"},
		{Key: "instance_url", Type: "string", Label: "Instance URL", LabelKey: "config.instance_url.label", Required: true, Placeholder: "https://acme.service-now.com", Help: "https only; no path.", HelpKey: "config.instance_url.help"},
		{Key: "mode", Type: "string", Label: "Mode", LabelKey: "config.mode.label", Default: "incident", Help: "incident (Table API) or event (Event Management, ITOM licence).", HelpKey: "config.mode.help"},
		{Key: "auth_type", Type: "string", Label: "Authentication", LabelKey: "config.auth_type.label", Default: "basic", Help: "basic or oauth (client credentials).", HelpKey: "config.auth_type.help"},
		{Key: "username", Type: "string", Label: "Integration user", LabelKey: "config.username.label", Help: "A dedicated user with Web service access only.", HelpKey: "config.username.help"},
		{Key: "password", Type: "secret", Label: "Password", LabelKey: "config.password.label", Secret: true},
		{Key: "client_id", Type: "string", Label: "OAuth client ID", LabelKey: "config.client_id.label"},
		{Key: "client_secret", Type: "secret", Label: "OAuth client secret", LabelKey: "config.client_secret.label", Secret: true},
		{Key: "caller_id", Type: "string", Label: "Caller (sys_id or user_name)", LabelKey: "config.caller_id.label", Help: "Required on most tenants.", HelpKey: "config.caller_id.help"},
		{Key: "default_assignment_group", Type: "string", Label: "Assignment group sys_id", LabelKey: "config.default_assignment_group.label"},
		{Key: "category", Type: "string", Label: "Category", LabelKey: "config.category.label", Default: "software"},
		{Key: "close_code", Type: "string", Label: "Resolution code", LabelKey: "config.close_code.label", Default: "Solution provided", Help: "Must match a close_code choice on the instance.", HelpKey: "config.close_code.help"},
		{Key: "event_source", Type: "string", Label: "Event source", LabelKey: "config.event_source.label", Default: "McHarbor"},
		{Key: "update_on_repeat", Type: "bool", Label: "Add a work note on repeat firing", LabelKey: "config.update_on_repeat.label", Default: true},
		{Key: "reopen_window_minutes", Type: "int", Label: "Reopen window (minutes)", LabelKey: "config.reopen_window_minutes.label", Default: 0, Min: intp(0), Max: intp(1440)},
		{Key: "poll_interval_minutes", Type: "int", Label: "Poll interval (minutes)", LabelKey: "config.poll_interval_minutes.label", Default: 5, Min: intp(0), Max: intp(60)},
		{Key: "severity_map", Type: "string", Label: "Severity map override (JSON)", LabelKey: "config.severity_map.label", Placeholder: `{"critical":{"impact":"1","urgency":"2"}}`},
		{Key: "verify_signature", Type: "bool", Label: "Require HMAC-signed webhooks", LabelKey: "config.verify_signature.label", Default: true, Help: "Turn off only when the sync uses Flow Designer, which cannot sign.", HelpKey: "config.verify_signature.help"},
	}
}
