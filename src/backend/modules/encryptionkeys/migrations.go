// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The key ring and re-encryption tables belong to this module; core applies them through
// db.ModuleMigrations inside db.Migrate, which is why the platform can load the ring right after it.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule("encryptionkeys", sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
