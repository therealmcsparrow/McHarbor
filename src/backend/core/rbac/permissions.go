// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

// Permission represents a granular access control permission.
type Permission string

// PermWildcard grants access to everything.
const PermWildcard Permission = "*"

// --- Containers ---
const (
	PermContainersView   Permission = "containers.view"
	PermContainersManage Permission = "containers.manage"
	PermContainersDelete Permission = "containers.delete"
	// PermContainersDebugShell places a static busybox inside a running container
	// so a distroless image can be debugged; strictly stronger than manage.
	PermContainersDebugShell Permission = "containers.debug_shell"
)

// --- Images ---
const (
	PermImagesView   Permission = "images.view"
	PermImagesManage Permission = "images.manage"
	PermImagesDelete Permission = "images.delete"
)

// --- Volumes ---
const (
	PermVolumesView   Permission = "volumes.view"
	PermVolumesManage Permission = "volumes.manage"
	PermVolumesDelete Permission = "volumes.delete"
)

// --- Networks ---
const (
	PermNetworksView   Permission = "networks.view"
	PermNetworksManage Permission = "networks.manage"
)

// --- Stacks ---
const (
	PermStacksView   Permission = "stacks.view"
	PermStacksManage Permission = "stacks.manage"
	PermStacksDelete Permission = "stacks.delete"
)

// --- Secrets ---
//
// Six keys rather than the usual three. `reveal` gates something
// categorically different from reading metadata — folding it into `view`
// would turn the list page into a credential dump — and `manage_global` is
// the only way to express "may manage secrets here, but not everywhere",
// given that scope lives on the row rather than on the permission.
//
// `apply` is separate from `manage` because propagating a rotation restarts
// containers and redeploys stacks. Rotating a value and taking someone's
// production stack down for thirty seconds are different authorities, and one
// key covering both would grant the second silently.
const (
	PermSecretsView         Permission = "secrets.view"
	PermSecretsManage       Permission = "secrets.manage"
	PermSecretsManageGlobal Permission = "secrets.manage_global"
	PermSecretsDelete       Permission = "secrets.delete"
	PermSecretsReveal       Permission = "secrets.reveal"
)

// --- Environments ---
const (
	PermEnvironmentsView   Permission = "environments.view"
	PermEnvironmentsManage Permission = "environments.manage"
)

// --- Users ---
const (
	PermUsersView   Permission = "users.view"
	PermUsersManage Permission = "users.manage"
)

// --- Settings ---
const (
	PermSettingsView   Permission = "settings.view"
	PermSettingsManage Permission = "settings.manage"
)

// --- Communications ---
const (
	PermCommunicationsView   Permission = "communications.view"
	PermCommunicationsManage Permission = "communications.manage"
)

// PermTerminalAccess gates opening an interactive terminal session in a container.
const PermTerminalAccess Permission = "terminal.access"

// PermLogsView gates reading container and system logs.
const PermLogsView Permission = "logs.view"

// --- API Keys ---
const (
	PermAPIKeysManage Permission = "api_keys.manage"
)

// --- Roles ---
const (
	PermRolesView   Permission = "roles.view"
	PermRolesManage Permission = "roles.manage"
)

// --- Host ---
const (
	PermHostView Permission = "host.view"
)

// PermSystemManage covers self-management actions on the McHarbor
// application itself (restart, stop, future install hooks). The
// Admin system role holds it via the wildcard; custom roles must
// be granted it explicitly.
const PermSystemManage Permission = "system.manage"

// PermSystemDemo switches the instance into and out of demo mode. It is apart
// from PermSystemManage because entering demo restarts onto a different database.
const PermSystemDemo Permission = "system.demo"

// PermMetricsScrape gates the Prometheus exposition at /api/metrics. It is its
// own key so a scrape-only API key can read fleet shape without host.view.
const PermMetricsScrape Permission = "metrics.scrape"

// --- Account (self / admin lifecycle) ---
// PermAccountSelfManage lets a user update their own profile, email,
// password, and MFA — the common authenticated-self surface.
// PermAccountManage is the admin-level counterpart that covers
// creating, disabling, enabling, and deleting other users' accounts.
const (
	PermAccountSelfManage Permission = "account.self.manage"
	PermAccountManage     Permission = "account.manage"
)

// --- Permissions meta ---
const (
	PermPermissionsView Permission = "permissions.view"
)

// --- Sessions ---
const (
	PermSessionsView Permission = "sessions.view"
)

// --- Audit ---
const (
	PermAuditView Permission = "audit.view"
)

// --- Workflows ---
const (
	PermWorkflowsView   Permission = "workflows.view"
	PermWorkflowsManage Permission = "workflows.manage"
	PermWorkflowsDelete Permission = "workflows.delete"
	PermSchedulesManage Permission = "schedules.manage"
)

// --- Webhooks / alerts / autoheal ---
const (
	PermAlertsView   Permission = "alerts.view"
	PermAlertsManage Permission = "alerts.manage"
	PermAlertsDelete Permission = "alerts.delete"
)

// --- Backups ---
const (
	PermBackupsView   Permission = "backups.view"
	PermBackupsManage Permission = "backups.manage"
	PermBackupsDelete Permission = "backups.delete"
	// Browsing an archive lists every file path it holds, which is worth
	// granting separately from the power to write those files back.
	PermRestoreView Permission = "restore.view"
	PermRestoreRun  Permission = "restore.run"
)

// --- Appstore / registry / plugins ---
const (
	PermPluginsView   Permission = "plugins.view"
	PermPluginsManage Permission = "plugins.manage"
	PermPluginsDelete Permission = "plugins.delete"
)

// --- Reconciler / updates ---
const (
	PermUpdatesView   Permission = "updates.view"
	PermUpdatesManage Permission = "updates.manage"
)

// --- Compliance ---
const (
	// PermComplianceView reads the compliance posture and downloads the report; it is
	// separate from settings.view so an auditor can hold it without seeing every setting.
	PermComplianceView Permission = "compliance.view"
)

// --- AI assistant ---
const (
	PermAIAssistantUse Permission = "ai_assistant.use"

	PermAIAssistantManage Permission = "ai_assistant.manage"
	PermAIAssistantAct    Permission = "ai_assistant.act"
)

// --- Observability / dashboards ---
const (
	PermMetricsView Permission = "metrics.view"
)

// --- RBAC / SCIM (v3) ---
const (
	PermRbacPoliciesView   Permission = "rbac.policies.view"
	PermRbacPoliciesManage Permission = "rbac.policies.manage"
)

// AllPermissions is every permission key, for the role editor and the contract
// test that asserts the catalog and this list agree.
//
// It is a function rather than a var so a key registered through
// RegisterPermissions is included without editing this list. The historical
// entries stay spelled out below.
func AllPermissions() []Permission {
	out := make([]Permission, 0, len(allPermissionsBase)+8)
	out = append(out, allPermissionsBase...)
	for _, e := range registeredPermissions() {
		out = append(out, e.Key)
	}
	for _, e := range modulePermissionEntries() {
		out = append(out, e.Key)
	}
	return out
}

var allPermissionsBase = []Permission{
	PermContainersView, PermContainersManage, PermContainersDelete, PermContainersDebugShell,
	PermImagesView, PermImagesManage, PermImagesDelete,
	PermVolumesView, PermVolumesManage, PermVolumesDelete,
	PermNetworksView, PermNetworksManage,
	PermStacksView, PermStacksManage, PermStacksDelete,
	PermSecretsView, PermSecretsManage, PermSecretsManageGlobal,
	PermSecretsDelete, PermSecretsReveal,
	PermEnvironmentsView, PermEnvironmentsManage,
	PermUsersView, PermUsersManage,
	PermSettingsView, PermSettingsManage,
	PermCommunicationsView, PermCommunicationsManage,
	PermTerminalAccess,
	PermLogsView,
	PermAPIKeysManage,
	PermRolesView, PermRolesManage,
	PermHostView,
	PermSystemManage,
	PermSystemDemo,
	PermMetricsScrape,
	PermAccountSelfManage, PermAccountManage,
	PermPermissionsView,
	PermSessionsView,
	PermAuditView,
	PermWorkflowsView, PermWorkflowsManage, PermWorkflowsDelete,
	PermSchedulesManage,
	PermAlertsView, PermAlertsManage, PermAlertsDelete,
	PermBackupsView, PermBackupsManage, PermBackupsDelete,
	PermRestoreView, PermRestoreRun,

	PermPluginsView, PermPluginsManage, PermPluginsDelete,
	PermComplianceView,
	PermUpdatesView, PermUpdatesManage,

	PermAIAssistantUse, PermAIAssistantAct, PermAIAssistantManage,
	PermMetricsView,
	PermRbacPoliciesView, PermRbacPoliciesManage,
}
