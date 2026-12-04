// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// StartTempSweeper sweeps crash leftovers from the backup temp folders and local destinations once now and then
// every hour, so a restart frees the space a full disk is missing; it stops when ctx ends.
func StartTempSweeper(ctx context.Context, db *sql.DB, dataDir string, logger *slog.Logger) {
	startTempSweepLoop(ctx, time.Hour, func() { RunTempSweep(ctx, db, dataDir, logger) })
}

// startTempSweepLoop runs sweep now and then every interval until ctx ends; the interval is a parameter so a
// test can prove the ticker fires without waiting an hour.
func startTempSweepLoop(ctx context.Context, interval time.Duration, sweep func()) {
	// goroutine lifecycle: ends when ctx is cancelled; the ticker is stopped on return.
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			sweep()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
