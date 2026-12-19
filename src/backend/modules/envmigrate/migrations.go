// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The migration tables live with the module; core applies them through db.ModuleMigrations once the
// core migrations have run. Neither table has a foreign key to environments, so a merge that deletes
// the old environment keeps the migration's history.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule("envmigrate", sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
