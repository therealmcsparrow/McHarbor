// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The IP allow-list and exchange columns live with this module, since the core migrations
// are frozen; core applies them through db.ModuleMigrations once the core set has run.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule("api_keys", sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
