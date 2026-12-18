// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"embed"
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The health-history tables were created by the frozen core set and are written only by
// this module, so their data repairs live here and core applies them through
// db.ModuleMigrations after the core migrations.
//
// 001 re-homes the NULL-environment rows the collector wrote while it swept the local
// alias "" next to the environment the pool resolved it to. A row moves to the one
// environment its container id was also recorded under; failing that, to the socket
// environment "" resolved to (the default, else the oldest). Anything else stays NULL:
// no environment, an agent default, or a container seen under two environments. The
// unique indexes are (container_id, sampled_at|probe_start|day), so changing only the
// environment can never collide, and re-running finds no NULL row it can place. The
// collector re-runs the same file (rehomeLocalHistory) at start and when an environment
// appears, so rows written while none existed do not hide behind a later one.
func init() {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // panic-ok: an embed pattern that cannot be sub-rooted is a build defect
	}
	if err := db.ModuleMigrations.RegisterModule("containers", sub); err != nil {
		panic(err) // panic-ok: a migration set two owners claim must abort start-up with its named error
	}
}
