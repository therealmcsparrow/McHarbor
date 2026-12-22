// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// MigrationOwner is the ledger prefix of the seal tables; no module may register under it.
const MigrationOwner = "unseal"

// Table names of the seal schema; core may not read a module's table, so this package owns them.
const (
	TableConfig      = "seal_config"
	TableEnvelopes   = "seal_envelopes"
	TableNodeState   = "seal_node_state"
	TableSessions    = "seal_share_sessions"
	TableSubmissions = "seal_share_submissions"
)

// ConfigRowID is the id of the single seal_config row; no row means the seal was never enabled.
const ConfigRowID = "seal"

// ConfigState is the cluster-wide seal_config.state.
type ConfigState string

// ConfigDisabled is the default: today's key sourcing, nothing wrapped.
const ConfigDisabled ConfigState = "disabled"

// ConfigEnabling covers the short data-dir steps of enabling, so a crash there is finished at boot.
const ConfigEnabling ConfigState = "enabling"

// ConfigEnabled means the master exists only inside envelopes.
const ConfigEnabled ConfigState = "enabled"

// ConfigDisabling covers the short data-dir steps of disabling.
const ConfigDisabling ConfigState = "disabling"

// The seal tables register from init() so they apply with the module set once a linked package
// imports this one; they are empty until an admin enables the seal.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule(MigrationOwner, sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
