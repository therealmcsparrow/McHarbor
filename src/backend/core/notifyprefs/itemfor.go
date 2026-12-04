// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notifyprefs

import "strings"

// areaByEntity maps an audit entity type, or its first underscore-separated
// word, to a catalog area. An entity type that matches neither is "other".
var areaByEntity = map[string]string{
	"container": AreaContainers, "container_events": AreaContainers, "update_policy": AreaContainers, "lifecycle_events": AreaContainers,
	"stack": AreaStacks, "git_repo": AreaStacks, "gitops": AreaStacks, "desired": AreaStacks, "config_sync": AreaStacks,
	"build": AreaStacks, "catalog": AreaStacks, "app": AreaStacks, "compose": AreaStacks, "git": AreaStacks,
	"image": AreaImages, "registry": AreaImages,
	"volume": AreaVolumesNets, "network": AreaVolumesNets,
	"environment": AreaEnvironment, "agent": AreaEnvironment, "cluster": AreaEnvironment, "host": AreaEnvironment, "maintenance": AreaEnvironment,
	"user": AreaAccess, "group": AreaAccess, "role": AreaAccess, "rbac": AreaAccess, "policy": AreaAccess, "permission": AreaAccess,
	"elevation": AreaAccess, "session": AreaAccess, "api": AreaAccess, "scim": AreaAccess, "identity": AreaAccess, "device": AreaAccess, "approval": AreaAccess,
	"plugin": AreaPlugins, "custom": AreaPlugins,
	"instance": AreaBackups, "backup": AreaBackups, "snapshot": AreaBackups, "storage": AreaBackups,
	"container_backup_run": AreaBackups, "container_backup_log": AreaBackups, "stack_git_backup": AreaBackups,
	"alert": AreaAlerts, "communication": AreaAlerts, "status": AreaAlerts, "incident": AreaAlerts, "support": AreaSystem,
	"autoheal": AreaAutoheal,
	"scan":     AreaSecurity, "sbom": AreaSecurity, "behaviour": AreaSecurity, "audit": AreaSecurity, "compliance": AreaSecurity, "scanner": AreaSecurity,
	"secret":   AreaSecrets,
	"workflow": AreaWorkflows, "runbook": AreaWorkflows, "schedule": AreaWorkflows,
	"settings": AreaSystem, "system": AreaSystem, "clock": AreaSystem, "license": AreaSystem, "mcharbor": AreaSystem, "database": AreaSystem,
	"table": AreaSystem, "widget": AreaSystem, "thing": AreaSystem, "push": AreaSystem, "update": AreaSystem, "ai": AreaSystem, "mfa": AreaAccess,
}

// AreaFor maps an audit entity type to a catalog area, tolerating plurals,
// dashes and prefixed names such as stack_git_backup; unknown types are "other".
func AreaFor(entityType string) string {
	norm := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(entityType)), "-", "_")
	if norm == "" {
		return AreaOther
	}
	if area, ok := areaByEntity[norm]; ok {
		return area
	}
	if area, ok := areaByEntity[strings.TrimSuffix(norm, "s")]; ok {
		return area
	}
	if first, _, found := strings.Cut(norm, "_"); found {
		if area, ok := areaByEntity[first]; ok {
			return area
		}
		if area, ok := areaByEntity[strings.TrimSuffix(first, "s")]; ok {
			return area
		}
	}
	return AreaOther
}

// ActionFor maps an audit action (dotted, or a bare token) to a canonical
// action key. The result may not exist in every area; ItemFor falls back to
// the area's "other" item in that case.
func ActionFor(action string) string {
	norm := strings.ToLower(strings.TrimSpace(action))
	token := norm
	if i := strings.LastIndex(norm, "."); i >= 0 {
		token = norm[i+1:]
	}
	token = strings.ReplaceAll(token, "-", "_")
	has := func(prefixes ...string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(token, p) {
				return true
			}
		}
		return false
	}
	switch {
	case token == "":
		return ActionOther
	case token == "assign_role":
		return ActionRoleAssigned
	case token == "unassign_role": //nolint:gosec // an audit action token, not a credential
		return ActionRoleUnassigned
	case token == "add_member":
		return ActionMemberAdded
	case token == "remove_member":
		return ActionMemberRemoved
	case token == "firing" || token == "fired":
		return ActionFired
	case token == "resolved":
		return ActionResolved
	case strings.HasSuffix(token, "_webhook"):
		return ActionWebhookChanged
	case has("deploy_agent", "agent_", "agents_", "self_update", "host_update", "host_link", "install_prerequisites"):
		return ActionAgentDeployed
	case has("maintenance", "host_reboot", "reboot"):
		return ActionMaintenance
	case has("reveal"):
		return ActionRevealed
	case has("revoke", "rotate", "force_reset", "admin_set_password", "mfa_", "unlock", "sudo_", "oauth_", "regenerate", "create_install_token"):
		return ActionCredentials
	case has("backup", "restore", "snapshot"):
		return ActionBackupRun
	case token == "pull":
		return ActionPulled
	case token == "start" || token == "started" || token == "up":
		return ActionStarted
	case token == "stop" || token == "stopped" || token == "down" || token == "kill" || token == "cancel":
		return ActionStopped
	case has("restart", "recreate"):
		return ActionRestarted
	case has("import", "metadata_imported"):
		return ActionImported
	case has("export"):
		return ActionExported
	case has("remove", "unlink"):
		return ActionRemoved
	case has("delete", "destroy", "purge", "prune", "cleanup", "cleaned", "cleared", "uninstall"):
		return ActionDeleted
	case has("create", "install", "upload", "generate", "adopt"):
		return ActionCreated
	case has("update", "set", "default_set", "tag", "enable", "disable", "activate", "designate", "undesignate", "flag", "unflag", "override", "reinstall", "approve", "deny", "decide", "link", "settings"):
		return ActionUpdated
	case has("run", "apply", "call", "sync", "git_sync", "reconcile", "migrate", "failover", "rollback", "automate", "test", "scan", "verify", "simulate", "dry_run", "writeback", "repair", "retry"):
		return ActionExecuted
	default:
		return ActionOther
	}
}

// ItemFor maps a producer's (entity type, action) pair to a catalog item key.
// It never returns a key outside the catalog: a pair the area cannot emit
// becomes "<area>.other", and an unknown entity becomes "other.other".
func ItemFor(entityType, action string) string {
	norm := strings.ToLower(strings.TrimSpace(action))
	switch {
	case norm == "audit.verified.scheduled":
		return ItemIntegrityFailed
	case norm == "clock.drift_check" || norm == "clock.boot_check":
		return ItemClockDrift
	case strings.HasPrefix(norm, "autoheal."):
		return ItemAutohealRestart
	case strings.HasPrefix(norm, "alert."):
		if act := ActionFor(norm); act == ActionFired || act == ActionResolved {
			return Key(AreaAlerts, act)
		}
		return Key(AreaAlerts, ActionOther)
	}
	area := AreaFor(entityType)
	act := ActionFor(norm)
	if area == AreaBackups && act == ActionExecuted {
		act = ActionBackupRun
	}
	key := Key(area, act)
	if Known(key) {
		return key
	}
	return Key(area, ActionOther)
}
