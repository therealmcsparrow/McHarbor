// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"os"
	"reflect"
	"testing"
)

// TestMergeKeepsTheTargetsDataRootAndAllocations runs the merge over the data-root tables as
// the dataroot module's own migration declares them: both environments hold a root (target
// wins, the source row is reported and left), and a name both allocated stays with the target
// while a name only the source held moves across. No merge code knows these tables; the schema
// walk finds their environment_id columns.
func TestMergeKeepsTheTargetsDataRootAndAllocations(t *testing.T) {
	ddl, err := os.ReadFile("../dataroot/migrations/172_data_roots.sql")
	if err != nil {
		t.Fatalf("reading the data-root migration: %v", err)
	}
	database := openMergeDB(t, mergeBackends[0])
	mustExec(t, database, string(ddl))

	mustExec(t, database, `INSERT INTO environment_data_roots (id, environment_id, data_root, grace_hours, created_at, updated_at)
		VALUES ('r1', ?, '/srv/src', 24, 't', 't'), ('r2', ?, '/srv/tgt', 48, 't', 't')`, mergeSrc, mergeTgt)
	mustExec(t, database, `INSERT INTO data_root_allocations (id, environment_id, name, kind, ref, path, created_at, updated_at)
		VALUES ('a1', ?, 'web', 'stack', 'web', '/srv/src/web', 't', 't'),
		       ('a2', ?, 'web', 'stack', 'web', '/srv/tgt/web', 't', 't'),
		       ('a3', ?, 'db', 'stack', 'db', '/srv/src/db', 't', 't')`, mergeSrc, mergeTgt, mergeSrc)

	result := runMerge(t, database, mergeBackends[0].driver)

	if got := column(t, database, `SELECT data_root FROM environment_data_roots WHERE environment_id = ?`, mergeTgt); !reflect.DeepEqual(got, []string{"/srv/tgt"}) {
		t.Errorf("target root %v, want its own kept", got)
	}
	if got := column(t, database, `SELECT id FROM environment_data_roots WHERE environment_id = ?`, mergeSrc); !reflect.DeepEqual(got, []string{"r1"}) {
		t.Errorf("source root row %v, want it left behind for the cascade", got)
	}
	if got := column(t, database, `SELECT path FROM data_root_allocations WHERE environment_id = ?`, mergeTgt); !reflect.DeepEqual(got, []string{"/srv/src/db", "/srv/tgt/web"}) {
		t.Errorf("target allocations %v", got)
	}
	discarded := map[string]int{}
	for _, entry := range result.Discarded {
		discarded[entry.Table+"."+entry.Column] = entry.Rows
	}
	want := map[string]int{"environment_data_roots.environment_id": 1, "data_root_allocations.environment_id": 1}
	if !reflect.DeepEqual(discarded, want) {
		t.Errorf("report discarded %v, want %v", discarded, want)
	}
}
