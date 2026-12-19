// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// ErrAccessLockMissing fails a folder-access write closed when the access lock row (migration 187)
// is gone: without it the write could not serialize with the others, so it does not run.
var ErrAccessLockMissing = errors.New("the vault's folder access lock is missing")

// accessLockNeeded reports whether folder-access transactions must take the access lock. SQLite
// serializes writers and fails a stale read snapshot (SQLITE_BUSY_SNAPSHOT, retried), so only a
// server database needs it; a test sets it to exercise the lock on SQLite.
var accessLockNeeded = func() bool {
	d := coredb.DriverOf()
	return d != "" && d != coredb.DriverSQLite
}

// lockFolderAccess takes the vault's folder-access lock for the rest of tx: a write to its one row,
// held until commit. Every grant change, folder delete, move and rename takes it as its
// transaction's first statement, so on Postgres, MySQL and SQL Server a grant change cannot land
// between a move's widening check and its write. A missing row or table fails closed.
func lockFolderAccess(ctx context.Context, tx execer) error {
	if !accessLockNeeded() {
		return nil
	}
	res, err := tx.ExecContext(ctx, "UPDATE secret_access_lock SET version = version + 1 WHERE id = 'folders'")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAccessLockMissing, err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrAccessLockMissing
	}
	return nil
}
