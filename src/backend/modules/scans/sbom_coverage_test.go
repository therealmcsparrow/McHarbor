// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

func TestSBOMCoverageReadsTheStore(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "sbom.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Log(err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := NewSBOMStore(database)
	if _, err := store.Save(context.Background(), SBOMRecord{ImageDigest: "sha256:aaa", Format: "cyclonedx", ImageRef: "app:1"}, []byte(`{}`), nil); err != nil {
		t.Fatal(err)
	}
	got, err := NewSBOMCoverage(database).SBOMCoverage(context.Background(), "env", []string{"sha256:aaa", "sha256:bbb"})
	if err != nil {
		t.Fatal(err)
	}
	if !got["sha256:aaa"] || got["sha256:bbb"] {
		t.Fatalf("coverage = %+v", got)
	}
}
