// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

// PermConfigSyncView exports configuration as YAML and plans an import. It never
// reveals a resource the caller could not already read: each kind is filtered by
// that kind's own view key.
const PermConfigSyncView Permission = "config_sync.view"

// PermConfigSyncManage applies an import plan. It is never enough on its own:
// every step is re-checked against the touched kind's own manage or delete key.
const PermConfigSyncManage Permission = "config_sync.manage"

func init() {
	RegisterPermissions(
		PermissionEntry{
			Key: PermConfigSyncView, Category: "config_sync", Action: "view",
			Description: "Export configuration as YAML files and plan an import. Each resource kind is " +
				"still filtered by its own view permission",
			Scope: string(ScopeGlobal),
		},
		PermissionEntry{
			Key: PermConfigSyncManage, Category: "config_sync", Action: "manage",
			Description: "Apply a configuration import plan. Every create, change or delete step also " +
				"requires the touched resource kind's own manage or delete permission",
			Scope: string(ScopeGlobal),
		},
	)
}
