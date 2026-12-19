// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package notifyprefs decides which in-app notifications a user sees: a fixed
// catalog of items (area and action), an administrator policy per item and a
// per-account preference where the policy allows one.
package notifyprefs

import "strings"

// Area keys, the first half of an item key.
const (
	AreaContainers  = "containers"
	AreaStacks      = "stacks"
	AreaImages      = "images"
	AreaVolumesNets = "volumes_networks"
	AreaEnvironment = "environments"
	AreaAccess      = "access"
	AreaPlugins     = "plugins"
	AreaBackups     = "backups"
	AreaAlerts      = "alerts"
	AreaAutoheal    = "autoheal"
	AreaSecurity    = "security"
	AreaSecrets     = "secrets"
	AreaWorkflows   = "workflows"
	AreaSystem      = "system"
	AreaOther       = "other"
)

// Action keys, the second half of an item key.
const (
	ActionCreated         = "created"
	ActionUpdated         = "updated"
	ActionDeleted         = "deleted"
	ActionRemoved         = "removed"
	ActionStarted         = "started"
	ActionStopped         = "stopped"
	ActionRestarted       = "restarted"
	ActionPulled          = "pulled"
	ActionImported        = "imported"
	ActionExported        = "exported"
	ActionRoleAssigned    = "role_assigned"
	ActionRoleUnassigned  = "role_unassigned"
	ActionMemberAdded     = "member_added"
	ActionMemberRemoved   = "member_removed"
	ActionAgentDeployed   = "agent_deployed"
	ActionWebhookChanged  = "webhook_changed"
	ActionExecuted        = "executed"
	ActionBackupRun       = "backup_run"
	ActionMaintenance     = "maintenance"
	ActionCredentials     = "credentials"
	ActionFired           = "fired"
	ActionResolved        = "resolved"
	ActionIntegrityFailed = "integrity_failed"
	ActionClockDrift      = "clock_drift"
	ActionRevealed        = "revealed"
	ActionRotationDue     = "rotation_due"
	ActionLeakFound       = "leak_found"
	ActionMessage         = "message"
	ActionOther           = "other"
)

// Source-specific item keys that producers outside the audit log set directly.
const (
	ItemSecretRevealed   = AreaSecrets + "." + ActionRevealed
	ItemSecretRotation   = AreaSecrets + "." + ActionRotationDue
	ItemSecretLeakFound  = AreaSecrets + "." + ActionLeakFound
	ItemWorkflowMessage  = AreaWorkflows + "." + ActionMessage
	ItemClockDrift       = AreaSystem + "." + ActionClockDrift
	ItemIntegrityFailed  = AreaSecurity + "." + ActionIntegrityFailed
	ItemAutohealRestart  = AreaAutoheal + "." + ActionRestarted
	ItemOtherOther       = AreaOther + "." + ActionOther
	itemKeySeparator     = "."
	maxItemKeyLength     = 80
	policyDefaultEnabled = true
)

// AreaDef is one group of the catalog and the actions that can occur in it.
type AreaDef struct {
	Key     string   `json:"key"`
	Actions []string `json:"actions"`
}

// catalog lists only the (area, action) pairs a producer can emit, so the
// settings screen is not a full grid of every area against every action.
var catalog = []AreaDef{
	{AreaContainers, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionStarted, ActionStopped, ActionRestarted, ActionExecuted, ActionOther}},
	{AreaStacks, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionStarted, ActionStopped, ActionRestarted, ActionImported, ActionExported, ActionExecuted, ActionWebhookChanged, ActionOther}},
	{AreaImages, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionRemoved, ActionPulled, ActionImported, ActionExported, ActionOther}},
	{AreaVolumesNets, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionRemoved, ActionImported, ActionExported, ActionOther}},
	{AreaEnvironment, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionStarted, ActionStopped, ActionAgentDeployed, ActionMaintenance, ActionExecuted, ActionCredentials, ActionOther}},
	{AreaAccess, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionRemoved, ActionRoleAssigned, ActionRoleUnassigned, ActionMemberAdded, ActionMemberRemoved, ActionCredentials, ActionOther}},
	{AreaPlugins, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionExecuted, ActionOther}},
	{AreaBackups, []string{ActionCreated, ActionUpdated, ActionDeleted, ActionBackupRun, ActionOther}},
	{AreaAlerts, []string{ActionFired, ActionResolved, ActionCreated, ActionUpdated, ActionDeleted, ActionOther}},
	{AreaAutoheal, []string{ActionRestarted, ActionOther}},
	{AreaSecurity, []string{ActionIntegrityFailed, ActionCreated, ActionUpdated, ActionDeleted, ActionExecuted, ActionExported, ActionOther}},
	{AreaSecrets, []string{ActionRevealed, ActionRotationDue, ActionLeakFound, ActionCreated, ActionUpdated, ActionDeleted, ActionCredentials, ActionOther}},
	{AreaWorkflows, []string{ActionMessage, ActionCreated, ActionUpdated, ActionDeleted, ActionExecuted, ActionOther}},
	{AreaSystem, []string{ActionClockDrift, ActionCreated, ActionUpdated, ActionDeleted, ActionImported, ActionExported, ActionExecuted, ActionCredentials, ActionOther}},
	{AreaOther, []string{ActionOther}},
}

var knownItems = func() map[string]struct{} {
	known := map[string]struct{}{}
	for _, area := range catalog {
		for _, action := range area.Actions {
			known[Key(area.Key, action)] = struct{}{}
		}
	}
	return known
}()

// Key joins an area and an action into the item key stored on a notification.
func Key(area, action string) string {
	return area + itemKeySeparator + action
}

// Catalog returns a copy of the catalog in display order.
func Catalog() []AreaDef {
	out := make([]AreaDef, len(catalog))
	for i, area := range catalog {
		out[i] = AreaDef{Key: area.Key, Actions: append([]string(nil), area.Actions...)}
	}
	return out
}

// ItemKeys returns every item key in catalog order.
func ItemKeys() []string {
	keys := make([]string, 0, len(knownItems))
	for _, area := range catalog {
		for _, action := range area.Actions {
			keys = append(keys, Key(area.Key, action))
		}
	}
	return keys
}

// Known reports whether key is an item in the catalog; a policy or preference
// for any other key is refused so the tables cannot fill with stray rows.
func Known(key string) bool {
	_, ok := knownItems[key]
	return ok
}

// SplitKey returns the area and action halves of an item key.
func SplitKey(key string) (area, action string) {
	area, action, _ = strings.Cut(key, itemKeySeparator)
	return area, action
}
