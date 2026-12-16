// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestBootAdoptRecordsConversionMarkers runs the start-up pass against the real
// migrated schema, so the secrets_meta table core/secrets writes is the one this
// module's migration creates.
func TestBootAdoptRecordsConversionMarkers(t *testing.T) {
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "boot.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}

	if err := coresecrets.NewService(database, enc, allowAll{}).BootAdopt(context.Background()); err != nil {
		t.Fatalf("BootAdopt: %v", err)
	}
	for _, key := range []string{"reference_conversion_cutoff", "reference_conversion_columns_done"} {
		var n int
		if err := database.QueryRow("SELECT COUNT(*) FROM secrets_meta WHERE id = ?", key).Scan(&n); err != nil || n != 1 {
			t.Fatalf("marker %s: count=%d err=%v; want one row", key, n, err)
		}
	}
}
