// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The span table and the role grant live with the module; core applies them through
// db.ModuleMigrations once the core migrations have run.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule("availability", sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
