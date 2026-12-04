// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "github.com/therealmcsparrow/mcharbor/core/plugin"

func intp(v int) *int { return &v }

// configSchema declares the channel fields; keys under config.* resolve in the plugin's own i18n namespace.
func configSchema() []plugin.ConfigFieldDecl {
	return []plugin.ConfigFieldDecl{
		{Key: "name", Type: "string", Label: "Channel name", LabelKey: "config.name.label", Required: true},
		{Key: "instance_url", Type: "string", Label: "Site URL", LabelKey: "config.instance_url.label", Required: true, Placeholder: "https://acme.atlassian.net", Help: "Base URL of the Jira site; https:// only.", HelpKey: "config.instance_url.help"},
		{Key: "deployment", Type: "string", Label: "Deployment", LabelKey: "config.deployment.label", Default: "cloud", Help: "cloud or datacenter.", HelpKey: "config.deployment.help"},
		{Key: "mode", Type: "string", Label: "Mode", LabelKey: "config.mode.label", Default: "request", Help: "request (service desk) or alerts (JSM Operations, Cloud only).", HelpKey: "config.mode.help"},
		{Key: "email", Type: "string", Label: "Account email (Cloud)", LabelKey: "config.email.label"},
		{Key: "api_token", Type: "secret", Label: "API token or PAT", LabelKey: "config.api_token.label", Required: true, Secret: true, Help: "Cloud API token of a dedicated agent account, or a Data Center personal access token. Encrypted at rest.", HelpKey: "config.api_token.help"},
		{Key: "service_desk_id", Type: "string", Label: "Service desk ID", LabelKey: "config.service_desk_id.label"},
		{Key: "request_type_id", Type: "string", Label: "Request type ID", LabelKey: "config.request_type_id.label"},
		{Key: "project_key", Type: "string", Label: "Project key", LabelKey: "config.project_key.label", Help: "Used in the dedup JQL.", HelpKey: "config.project_key.help"},
		{Key: "raise_on_behalf_of", Type: "string", Label: "Raise on behalf of (accountId or username)", LabelKey: "config.raise_on_behalf_of.label"},
		{Key: "resolve_transition", Type: "string", Label: "Resolve transition name", LabelKey: "config.resolve_transition.label", Default: "Resolve"},
		{Key: "resolution_name", Type: "string", Label: "Resolution", LabelKey: "config.resolution_name.label", Default: "Done", Help: "Empty if the transition screen has no Resolution field.", HelpKey: "config.resolution_name.help"},
		{Key: "cancel_resolutions", Type: "string", Label: "Resolutions that mean cancelled", LabelKey: "config.cancel_resolutions.label", Default: "Won't Do,Declined,Cancelled,Duplicate"},
		{Key: "send_priority", Type: "bool", Label: "Send priority", LabelKey: "config.send_priority.label", Default: true, Help: "Priority must be on the request type form.", HelpKey: "config.send_priority.help"},
		{Key: "cloud_id", Type: "string", Label: "Cloud ID (alerts mode)", LabelKey: "config.cloud_id.label", Help: "Auto-detected by Test connection when empty.", HelpKey: "config.cloud_id.help"},
		{Key: "default_assignment_group", Type: "string", Label: "Responder team ID (alerts mode)", LabelKey: "config.default_assignment_group.label"},
		{Key: "update_on_repeat", Type: "bool", Label: "Comment on repeat firing", LabelKey: "config.update_on_repeat.label", Default: true},
		{Key: "reopen_window_minutes", Type: "int", Label: "Reopen window (minutes)", LabelKey: "config.reopen_window_minutes.label", Default: 0, Min: intp(0), Max: intp(1440), Help: "Not supported in request mode.", HelpKey: "config.reopen_window_minutes.help"},
		{Key: "poll_interval_minutes", Type: "int", Label: "Poll interval (minutes)", LabelKey: "config.poll_interval_minutes.label", Default: 5, Min: intp(0), Max: intp(60)},
		{Key: "severity_map", Type: "string", Label: "Severity map override (JSON)", LabelKey: "config.severity_map.label", Placeholder: `{"critical":{"priority":"Blocker","alert":"P2"}}`},
		{Key: "verify_signature", Type: "bool", Label: "Require signed webhooks", LabelKey: "config.verify_signature.label", Default: true, Help: "Reject inbound webhooks that carry neither an HMAC signature nor the secret header.", HelpKey: "config.verify_signature.help"},
	}
}
