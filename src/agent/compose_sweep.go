// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// composeRunStaleAfter is how old a compose snapshot folder must be before the boot sweep removes it;
// the host bounds one compose command to 10 minutes, so no live run is this old.
const composeRunStaleAfter = 30 * time.Minute

// sweepComposeRuns deletes the run-* snapshot folders a crashed deploy left under dataDir/compose-runs.
// Only a real folder older than composeRunStaleAfter is touched; a link is never followed.
func sweepComposeRuns(dataDir string, now time.Time, logger *slog.Logger) int {
	if dataDir == "" {
		dataDir = defaultAgentDataDir
	}
	parent := filepath.Join(dataDir, "compose-runs")
	entries, err := os.ReadDir(parent)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Warn("compose snapshot sweep skipped", "path", parent, "error", err)
		}
		return 0
	}
	removed := 0
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "run-") {
			continue
		}
		path := filepath.Join(parent, e.Name())
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || now.Sub(info.ModTime()) <= composeRunStaleAfter {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			logger.Warn("stale compose snapshot not removed", "path", path, "error", err)
			continue
		}
		removed++
	}
	if removed > 0 {
		logger.Info("removed stale compose snapshots", "count", removed)
	}
	return removed
}
