// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"database/sql"
	"fmt"
)

// PermissionEntry describes one row in the permission_catalog table.
// Server is the source of truth; the constants in permissions.go are
// the fast-path symbols referenced in code, but every entry here is
// mirrored into the database by CatalogSeed.
type PermissionEntry struct {
	Key         Permission
	Category    string
	Action      string
	Description string
	Scope       string // "global" | "environment" | "stack" | "owner" | "account"
}

// CatalogSeed returns the canonical list of all known permissions.
// This is called once at startup by the rbac module's seed function
// and is used by the UI /auth/permissions/catalog endpoint.
//
// The list is grouped by category. Adding a permission requires:
//  1. Adding a const in permissions.go.
//  2. Adding an entry here.
//  3. Updating AllPermissions slice in permissions.go.
//
// A new area should use rbac.RegisterPermissions from its own file instead,
// which takes all three in one call so they cannot disagree — see
// catalog_extra.go for why that matters. A module's own keys live in the
// module (modules/<m>/permissions.go) and arrive through ModulePermissions,
// appended after the core entries in module-name order.
func CatalogSeed() []PermissionEntry {
	return append(coreCatalog(), modulePermissionEntries()...)
}

// coreCatalog is the part of the catalog core declares: the historical list below plus the
// RegisterPermissions seam. A module key may never repeat one of these.
func coreCatalog() []PermissionEntry {
	base := []PermissionEntry{
		// Containers
		{PermContainersView, "containers", "view", "View container details, logs, stats", "environment"},
		{PermContainersManage, "containers", "manage", "Start, stop, restart, exec into containers", "owner"},
		{PermContainersDelete, "containers", "delete", "Remove or kill containers", "environment"},
		{PermContainersDebugShell, "containers", "debug_shell", "Upload a temporary static busybox into a shell-less container and open a shell with it", "environment"},

		// Images
		{PermImagesView, "images", "view", "Inspect images and layers", "environment"},
		{PermImagesManage, "images", "manage", "Pull, push, tag, build images", "owner"},
		{PermImagesDelete, "images", "delete", "Remove images from registry cache", "environment"},

		// Volumes
		{PermVolumesView, "volumes", "view", "List and inspect volumes", "environment"},
		{PermVolumesManage, "volumes", "manage", "Create volumes and mounts", "owner"},
		{PermVolumesDelete, "volumes", "delete", "Remove volumes", "environment"},

		// Networks
		{PermNetworksView, "networks", "view", "List and inspect networks", "environment"},
		{PermNetworksManage, "networks", "manage", "Create, connect, disconnect networks", "owner"},

		// Stacks
		{PermStacksView, "stacks", "view", "List and inspect Compose stacks", "environment"},
		{PermStacksManage, "stacks", "manage", "Create, edit, deploy stacks", "stack"},
		{PermStacksDelete, "stacks", "delete", "Remove stacks", "environment"},

		// Secrets
		{PermSecretsView, "secrets", "view", "List secret names and metadata (never values)", "environment"},
		{PermSecretsManage, "secrets", "manage", "Create and rotate environment and stack secrets", "environment"},
		{PermSecretsManageGlobal, "secrets", "manage_global", "Create and rotate secrets visible to every environment", "global"},
		{PermSecretsDelete, "secrets", "delete", "Remove secrets", "environment"},
		{PermSecretsReveal, "secrets", "reveal", "Read a stored secret value in plaintext", "environment"},

		// Environments
		{PermEnvironmentsView, "environments", "view", "List and inspect environments", "global"},
		{PermEnvironmentsManage, "environments", "manage", "Add, edit, remove environments", "global"},

		// Users
		{PermUsersView, "users", "view", "List and inspect users", "global"},
		{PermUsersManage, "users", "manage", "Update user profiles and roles", "account"},

		// Settings
		{PermSettingsView, "settings", "view", "View system settings", "global"},
		{PermSettingsManage, "settings", "manage", "Update system settings", "global"},

		// Communications
		{PermCommunicationsView, "communications", "view", "View notification channels", "global"},
		{PermCommunicationsManage, "communications", "manage", "Manage notification channels", "global"},

		// Store: Apps

		// Store: Nodes

		// Store: Widgets

		// Terminal
		{PermTerminalAccess, "terminal", "access", "Open interactive terminal sessions", "environment"},

		// Logs
		{PermLogsView, "logs", "view", "View container and workload logs", "environment"},

		// Host OS updates

		// Host systemd services

		// API Keys
		{PermAPIKeysManage, "api_keys", "manage", "Create, edit, revoke API keys", "account"},

		// Groups

		// Roles
		{PermRolesView, "roles", "view", "List roles and permissions", "global"},
		{PermRolesManage, "roles", "manage", "Create, edit, remove roles", "global"},

		// Scans

		// Host
		{PermHostView, "host", "view", "View host metrics and Docker daemon", "environment"},

		// System
		{PermSystemManage, "system", "manage", "Self-management actions on McHarbor", "global"},
		{PermSystemDemo, "system", "demo", "Enter, exit and reset demo mode", "global"},
		{PermMetricsScrape, "metrics", "scrape", "Scrape McHarbor's own Prometheus metrics", "global"},

		// Database

		// ─── Foundational (meta) ───
		{PermPermissionsView, "permissions", "view", "Read the permission catalog and effective permissions", "global"},
		{PermSessionsView, "sessions", "view", "List active sessions", "account"},
		{PermAccountSelfManage, "account", "self.manage", "Update own profile, email, password, MFA", "account"},
		{PermAccountManage, "account", "manage", "Create, disable, enable, delete accounts", "account"},

		// ─── Audit ───
		{PermAuditView, "audit", "view", "Read the audit log", "global"},

		// ─── Instance backup ───

		// ─── Notifications ───

		// ─── Workflows ───
		{PermWorkflowsView, "workflows", "view", "List and inspect workflows", "global"},
		{PermWorkflowsManage, "workflows", "manage", "Create, edit workflows", "global"},
		{PermWorkflowsDelete, "workflows", "delete", "Delete workflows", "global"},
		{PermSchedulesManage, "schedules", "manage", "Create / edit schedules", "global"},

		// ─── Webhooks / alerts / autoheal ───
		{PermAlertsView, "alerts", "view", "List alert rules", "global"},
		{PermAlertsManage, "alerts", "manage", "Create / edit alert rules", "global"},
		{PermAlertsDelete, "alerts", "delete", "Delete alert rules", "global"},

		// ─── Backups ───
		{PermBackupsView, "backups", "view", "View backup plans, runs, and the backups page", "environment"},
		{PermBackupsManage, "backups", "manage", "Create / edit backup plans and run backups", "owner"},
		{PermBackupsDelete, "backups", "delete", "Delete backup plans and runs", "environment"},

		// ─── Restore ───
		{PermRestoreView, "restore", "view", "Browse the contents of a backup archive", "environment"},
		{PermRestoreRun, "restore", "run", "Restore a backup into a container", "environment"},

		// ─── Git / GitOps ───

		// ─── Registry / plugins ───

		{PermPluginsView, "plugins", "view", "List installed plugins", "global"},
		{PermPluginsManage, "plugins", "manage", "Install / configure plugins", "global"},
		{PermPluginsDelete, "plugins", "delete", "Uninstall plugins", "global"},

		// ─── Storage ───

		// ─── Reconciler / updates ───
		{PermComplianceView, "compliance", "view", "View the compliance posture and download compliance reports", "global"},
		{PermUpdatesView, "updates", "view", "View available updates", "environment"},
		{PermUpdatesManage, "updates", "manage", "Trigger an update", "environment"},

		// ─── MFA / identity ───

		// ─── AI assistant ───
		{PermAIAssistantUse, "ai_assistant", "use", "Send prompts to AI assistant", "global"},
		{PermAIAssistantAct, "ai_assistant", "act", "Consent to and execute assistant-proposed actions", "global"},
		{PermAIAssistantManage, "ai_assistant", "manage", "Configure AI assistant provider, models", "global"},

		// ─── Events / activity / metrics / dashboards ───
		{PermMetricsView, "metrics", "view", "View metrics and charts", "environment"},

		// ─── ABAC policies (v3) ───
		{PermRbacPoliciesView, "rbac", "policies.view", "List ABAC policies and their history", "global"},
		{PermRbacPoliciesManage, "rbac", "policies.manage", "Create, edit, delete, and enable ABAC policies", "global"},

		// ─── SCIM (v3) ───

		// License
	}
	// Entries an area declared beside its own constants, through
	// RegisterPermissions. Appended rather than merged so the list above stays
	// the historical record of what shipped when.
	return append(base, registeredPermissions()...)
}

// UpsertCatalog inserts (or updates) every entry from CatalogSeed
// into the permission_catalog table. Idempotent — safe to call on
// every startup.
func UpsertCatalog(db DBExecutor) error {
	// bounded by the compiled-in permission catalog
	for _, e := range CatalogSeed() {
		if _, err := db.Exec(`
			INSERT INTO permission_catalog (key, category, action, description, scope, is_system, added_at)
			VALUES (?, ?, ?, ?, ?, 1, CURRENT_TIMESTAMP)
			ON CONFLICT (key) DO UPDATE SET
				category = EXCLUDED.category,
				action = EXCLUDED.action,
				description = EXCLUDED.description,
				scope = EXCLUDED.scope
		`, string(e.Key), e.Category, e.Action, e.Description, e.Scope); err != nil {
			return fmt.Errorf("upserting permission %s: %w", e.Key, err)
		}
	}
	return nil
}

// DBExecutor is the minimal interface UpsertCatalog needs.
// *sql.DB and *sql.Tx both satisfy it.
type DBExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
}
