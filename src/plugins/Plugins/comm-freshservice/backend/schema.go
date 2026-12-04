// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "github.com/therealmcsparrow/mcharbor/core/plugin"

func intp(v int) *int { return &v }

// configSchema returns the channel fields; default_assignment_group holds a Freshservice group id
// because the group, not an individual agent, is the queue a ticket lands in.
func configSchema() []plugin.ConfigFieldDecl {
	return []plugin.ConfigFieldDecl{
		{Key: "name", Type: "string", Label: "Channel name", LabelKey: "config.name.label", Required: true},
		{Key: "instance_url", Type: "string", Label: "Helpdesk URL", LabelKey: "config.instance_url.label", Required: true, Placeholder: "https://acme.freshservice.com", Help: "Base URL of the Freshservice account; https:// only.", HelpKey: "config.instance_url.help"},
		{Key: "api_key", Type: "secret", Label: "API key", LabelKey: "config.api_key.label", Required: true, Secret: true, Help: "API key of a dedicated agent that can create and edit tickets. Encrypted at rest.", HelpKey: "config.api_key.help"},
		{Key: "requester_email", Type: "string", Label: "Requester email", LabelKey: "config.requester_email.label", Required: true, Placeholder: "mcharbor@example.com", Help: "Requester the tickets are raised for; Freshservice creates it when unknown.", HelpKey: "config.requester_email.help"},
		{Key: "default_assignment_group", Type: "string", Label: "Group ID", LabelKey: "config.default_assignment_group.label", Help: "Optional numeric id of the group new tickets go to.", HelpKey: "config.default_assignment_group.help"},
		{Key: "category", Type: "string", Label: "Category", LabelKey: "config.category.label"},
		{Key: "source_id", Type: "int", Label: "Source ID", LabelKey: "config.source_id.label", Default: 2, Help: "2 is Portal; use the id of your custom Monitoring source if you have one.", HelpKey: "config.source_id.help"},
		{Key: "correlation_mode", Type: "string", Label: "Correlation", LabelKey: "config.correlation_mode.label", Default: "tag", Help: "tag or custom_field.", HelpKey: "config.correlation_mode.help"},
		{Key: "correlation_field", Type: "string", Label: "Custom field name", LabelKey: "config.correlation_field.label", Placeholder: "mcharbor_key"},
		{Key: "resolve_fields", Type: "string", Label: "Extra fields on resolve (JSON)", LabelKey: "config.resolve_fields.label", Placeholder: `{"custom_fields":{"resolution_code":"Monitoring"}}`},
		{Key: "ack_status_ids", Type: "string", Label: "Custom status IDs meaning acknowledged", LabelKey: "config.ack_status_ids.label", Placeholder: "6,7"},
		{Key: "cancel_status_ids", Type: "string", Label: "Custom status IDs meaning cancelled", LabelKey: "config.cancel_status_ids.label"},
		{Key: "update_on_repeat", Type: "bool", Label: "Add a private note on repeat firing", LabelKey: "config.update_on_repeat.label", Default: true},
		{Key: "reopen_window_minutes", Type: "int", Label: "Reopen window (minutes)", LabelKey: "config.reopen_window_minutes.label", Default: 0, Min: intp(0), Max: intp(1440)},
		{Key: "poll_interval_minutes", Type: "int", Label: "Poll interval (minutes)", LabelKey: "config.poll_interval_minutes.label", Default: 5, Min: intp(0), Max: intp(60)},
		{Key: "severity_map", Type: "string", Label: "Severity map override (JSON)", LabelKey: "config.severity_map.label", Placeholder: `{"critical":{"priority":4,"urgency":3,"impact":3}}`},
	}
}
