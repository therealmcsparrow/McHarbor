// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// connMaxIdleTime is how long a pooled connection may sit unused before it is
// closed. One policy for all three drivers: it is about the network and the
// server's own idle timeout, not about which SQL dialect is on the far end.
const connMaxIdleTime = 5 * time.Minute

// sqliteConnectionPragmas are applied by the driver to every connection it opens.
// busy_timeout comes first so the journal_mode switch waits for a lock instead of failing.
var sqliteConnectionPragmas = []string{
	"busy_timeout(60000)",
	"journal_mode(WAL)",
	"foreign_keys(ON)",
	"synchronous(NORMAL)",
	"cache_size(-100000)",
	"temp_store(MEMORY)",
	"wal_autocheckpoint(1000)",
}

// sqliteDSN builds the connection string for dbPath with every per-connection pragma attached.
func sqliteDSN(dbPath string) string {
	var b strings.Builder
	b.WriteString("file:")
	b.WriteString(dbPath)
	for i, p := range sqliteConnectionPragmas {
		if i == 0 {
			b.WriteString("?")
		} else {
			b.WriteString("&")
		}
		b.WriteString("_pragma=")
		b.WriteString(p)
	}
	return b.String()
}

// openSQLite opens the single-file database used by single-node
// installs. WAL mode is enabled so the event collector, metrics
// scraper, and concurrent backup progress writes can all hit the
// database in parallel without tripping the writer lock.
//
// The connection pool is tuned so progress updates from concurrent
// backup runs, the metrics collector, the activity collector, the
// alerts engine, the autoheal engine, and the backup scheduler can
// all queue on the writer lock without tripping the busy timeout.
//
// Every pragma rides on the DSN as a `_pragma` parameter, which modernc.org/sqlite
// runs on each connection it opens. The old `_busy_timeout` form applied to
// the first connection only, so pool growth after open came up unprotected.
func openSQLite(dbPath string) (*sql.DB, error) {
	return openSQLiteContext(context.Background(), dbPath, nil)
}

// openSQLiteContext is openSQLite with the caller's context bounding the ping and planner refresh.
func openSQLiteContext(ctx context.Context, dbPath string, wrap ConnectorWrapper) (*sql.DB, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating database directory: %w", err)
	}

	database, err := openDriver("sqlite", sqliteDSN(dbPath), DriverSQLite, wrap)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite database: %w", err)
	}

	database.SetMaxOpenConns(16)
	database.SetMaxIdleConns(8)
	database.SetConnMaxIdleTime(connMaxIdleTime)

	if err := database.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("pinging sqlite database: %w", err)
	}

	// Before the first request, and once rather than per pooled connection: the
	// statistics live in the file, so every connection plans with them. A
	// failure only costs plan quality, so it is logged and the open goes on.
	if err := Optimize(ctx, database, DriverSQLite); err != nil {
		slog.Warn("sqlite planner statistics not refreshed at open", "path", dbPath, "error", err)
	}

	slog.Info("database opened", "driver", DriverSQLite, "path", dbPath)
	return database, nil
}
