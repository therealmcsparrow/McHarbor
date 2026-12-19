// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"sort"
	"strings"
	"testing"
)

// hostReservedCLINames mirrors core/pluginruntime/cli_reserved.go.
//
// It is duplicated rather than imported because the CLI is a separate Go module
// and importing the backend would pull its whole dependency set into this
// binary. The test below is what keeps the copy honest: a core command added
// without updating the host list would let a plugin claim its name.
var hostReservedCLINames = []string{
	"agent", "ai", "alert", "alerts", "api-key", "api-keys", "app", "apps", "approvals",
	"audit", "availability", "backup", "backups", "build", "builds", "capacity", "catalog", "catalogs", "cluster",
	"compliance", "completion", "config", "container", "containers", "context", "ctr", "docs",
	"doctor", "elevation", "elevations", "env", "environment", "explain", "gitops",
	"group", "groups", "help", "host", "identity", "image", "images",
	"leakscan", "link", "links", "login", "logout", "mcp", "module", "network", "networks", "plugin", "plugins",
	"policies", "policy", "runbooks", "runbook", "restore", "role", "roles", "sbom", "scan", "scim",
	"settings", "stack", "stacks", "status", "status-page", "status-pages", "support", "tui", "ui",
	"user", "users", "version", "volume", "volumes", "whoami", "widgets",
}

// pendingHostReservation lists core command names the host list has not reserved yet, with
// why. Reserving one means editing core/pluginruntime/cli_reserved.go, which is plugin-linked
// and so waits for a full plugin rebuild release. Safe meanwhile because the plugin CLI
// contract is not built, so no plugin can register a top-level command.
var pendingHostReservation = map[string]string{
	"encryption": "reserve in core/pluginruntime/cli_reserved.go in the scheduled full plugin-rebuild release; see .references/todo/2026-12-17-1300-encryption-key-ring-deferred.md",
	"import":     "reserve in core/pluginruntime/cli_reserved.go in the scheduled full plugin-rebuild release; see .references/todo/2026-12-18-1527-importer-followups.md",
	"secret":     "reserve in core/pluginruntime/cli_reserved.go in the scheduled full plugin-rebuild release; see .references/todo/2026-12-16-2000-vault-links-deferred.md",
	"secrets":    "reserve in core/pluginruntime/cli_reserved.go in the scheduled full plugin-rebuild release; see .references/todo/2026-12-16-2000-vault-links-deferred.md",
	"token":      "reserve in core/pluginruntime/cli_reserved.go in the scheduled full plugin-rebuild release; see .references/todo/2026-12-18-0815-oidc-workload-identity.md",
}

// TestPendingHostReservationIsCleanedUp fails once a pending name is also in the host list, so
// the entry is removed when the reservation lands.
func TestPendingHostReservationIsCleanedUp(t *testing.T) {
	for _, name := range hostReservedCLINames {
		if why, pending := pendingHostReservation[name]; pending {
			t.Errorf("%q is reserved now; remove it from pendingHostReservation (%s)", name, why)
		}
	}
}

// TestEveryCoreCommandIsReservedAgainstPlugins: a core command the host does not
// know about is a name a plugin can claim, and then `mcharbor <name>` quietly
// means something else.
func TestEveryCoreCommandIsReservedAgainstPlugins(t *testing.T) {
	t.Setenv("MCHARBOR_CONFIG_DIR", t.TempDir())
	t.Setenv("MCHARBOR_NO_PLUGIN_CLI", "1")
	root, _ := NewRoot(&bytes.Buffer{}, &bytes.Buffer{})

	reserved := map[string]bool{}
	for _, name := range hostReservedCLINames {
		reserved[name] = true
	}

	var missing []string
	for _, c := range root.Commands() {
		for _, name := range append([]string{c.Name()}, c.Aliases...) {
			if _, pending := pendingHostReservation[name]; !reserved[name] && !pending {
				missing = append(missing, name)
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("these core command names are not reserved against plugin roots — add them to "+
			"core/pluginruntime/cli_reserved.go and to hostReservedCLINames here: %s",
			strings.Join(missing, ", "))
	}
}

// TestReservedNamesAreNotAlreadyPluginRoots keeps the list from drifting the
// other way: a name reserved here but absent from the tree is dead weight that
// blocks a plugin for no reason.
func TestReservedNamesAreNotAlreadyPluginRoots(t *testing.T) {
	t.Setenv("MCHARBOR_CONFIG_DIR", t.TempDir())
	t.Setenv("MCHARBOR_NO_PLUGIN_CLI", "1")
	root, _ := NewRoot(&bytes.Buffer{}, &bytes.Buffer{})

	present := map[string]bool{"help": true, "completion": true}
	for _, c := range root.Commands() {
		present[c.Name()] = true
		for _, a := range c.Aliases {
			present[a] = true
		}
	}
	var stale []string
	for _, name := range hostReservedCLINames {
		if !present[name] {
			stale = append(stale, name)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		t.Errorf("these names are reserved but are not core commands, so they block a plugin "+
			"for no reason: %s", strings.Join(stale, ", "))
	}
}
