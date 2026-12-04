// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The ai_assistant keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermAIAssistantView rbac.Permission = "ai_assistant.view"
	// PermAIAssistantMCP lets an API key reach the MCP endpoint; each tool still needs its own keys.
	PermAIAssistantMCP rbac.Permission = "ai_assistant.mcp"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAIAssistantView, Category: "ai_assistant", Action: "view", Description: "View AI assistant", Scope: "global"},
	{Key: PermAIAssistantMCP, Category: "ai_assistant", Action: "mcp", Description: "Use McHarbor tools from an outside agent over MCP", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("ai_assistant", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
