// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The plugin_catalog_trust table is this module's own schema, so it ships with the module and
// core applies it through db.ModuleMigrations after the core set.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule("appstore_plugins", sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
