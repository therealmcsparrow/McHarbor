// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notifyprefs

import "testing"

func TestItemForCoversEveryProducer(t *testing.T) {
	cases := []struct{ entity, action, want string }{
		{"container", "container.start", "containers.started"},
		{"container", "container.delete", "containers.deleted"},
		{"containers", "restart", "containers.restarted"},
		{"stack", "stack.down", "stacks.stopped"},
		{"stack", "create_webhook", "stacks.webhook_changed"},
		{"image", "image.pull", "images.pulled"},
		{"volume", "volume.prune", "volumes_networks.deleted"},
		{"network", "network.create", "volumes_networks.created"},
		{"environment", "deploy_agent", "environments.agent_deployed"},
		{"environment", "maintenance_enter", "environments.maintenance"},
		{"user", "assign_role", "access.role_assigned"},
		{"group", "add_member", "access.member_added"},
		{"role", "remove_member", "access.member_removed"},
		{"api_key", "revoke", "access.credentials"},
		{"plugin", "uninstall", "plugins.deleted"},
		{"instance_backup", "backup", "backups.backup_run"},
		{"container_backup_run", "run", "backups.backup_run"},
		{"alert", "alert.firing", "alerts.fired"},
		{"alert", "alert.resolved", "alerts.resolved"},
		{"alert", "alert.weird", "alerts.other"},
		{"alert", "update", "alerts.updated"},
		{"container", "autoheal.container_restarted", "autoheal.restarted"},
		{"audit_log", "audit.verified.scheduled", "security.integrity_failed"},
		{"clock", "clock.drift_check", "system.clock_drift"},
		{"secret", "reveal_secret", "secrets.revealed"},
		{"secret", "delete_secret", "secrets.deleted"},
		{"workflow", "run", "workflows.executed"},
		{"settings", "update", "system.updated"},
		{"scan", "scan", "security.executed"},
		{"totally_new_thing", "update", "other.other"},
		{"", "", "other.other"},
		{"container", "frobnicate", "containers.other"},
		{"container", "created", "containers.created"},
		{"volume", "exported", "volumes_networks.exported"},
	}
	for _, c := range cases {
		if got := ItemFor(c.entity, c.action); got != c.want {
			t.Errorf("ItemFor(%q, %q) = %q, want %q", c.entity, c.action, got, c.want)
		}
	}
}

func TestItemForNeverLeavesTheCatalog(t *testing.T) {
	entities := []string{"", "container", "stack", "image", "volume", "network", "environment", "agent", "user", "group", "role", "plugin",
		"instance_backup", "alert", "secret", "workflow", "scan", "audit_log", "settings", "clock", "status_page", "nonsense", "notifications"}
	actions := []string{"", "create", "created", "update", "delete", "remove", "start", "stop", "restart", "pull", "import", "export",
		"assign_role", "unassign_role", "add_member", "remove_member", "deploy_agent", "create_webhook", "alert.firing", "reveal_env",
		"rotate_token", "restore", "sync_now", "x.y.z", "UPPER", "weird-token"}
	for _, e := range entities {
		for _, a := range actions {
			if key := ItemFor(e, a); !Known(key) {
				t.Errorf("ItemFor(%q, %q) = %q, not in the catalog", e, a, key)
			}
		}
	}
}

func TestCatalogHasNoDuplicatesAndEveryAreaHasOther(t *testing.T) {
	seen := map[string]bool{}
	for _, area := range Catalog() {
		hasOther := false
		for _, action := range area.Actions {
			key := Key(area.Key, action)
			if seen[key] {
				t.Errorf("duplicate catalog item %s", key)
			}
			seen[key] = true
			if action == ActionOther {
				hasOther = true
			}
		}
		if !hasOther {
			t.Errorf("area %s has no other item to fall back to", area.Key)
		}
	}
	if len(ItemKeys()) != len(seen) {
		t.Errorf("ItemKeys returned %d, catalog has %d", len(ItemKeys()), len(seen))
	}
}

func TestEffectiveResolution(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name string
		p    Policy
		pref *bool
		want bool
	}{
		{"off for everyone hides it even if the user wants it", Policy{false, true}, &yes, false},
		{"on and locked ignores the user's off", Policy{true, false}, &no, true},
		{"on and changeable follows the user's off", Policy{true, true}, &no, false},
		{"on and changeable defaults to shown", Policy{true, true}, nil, true},
	}
	for _, c := range cases {
		if got := Effective(c.p, c.pref); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
