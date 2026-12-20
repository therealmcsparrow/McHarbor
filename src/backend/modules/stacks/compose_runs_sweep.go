// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// composeRunStaleAfter is how old a snapshot folder must be before the boot sweep removes it: twice
// the longest compose command, so no run of a node sharing the data dir can still be using it.
const composeRunStaleAfter = 2 * composeCommandTimeout

// composeRunsDir is the folder the run snapshots are made in.
func (s *Service) composeRunsDir() string {
	if s.dataDir == "" {
		return filepath.Join(os.TempDir(), "mcharbor-compose-runs")
	}
	return filepath.Join(s.dataDir, "compose-runs")
}

// SweepComposeRuns removes the private snapshot folders a crash during a deploy left behind. Only a
// real folder named run-* older than composeRunStaleAfter is touched; a link is never followed.
func (s *Service) SweepComposeRuns() {
	removed := sweepComposeRuns(s.composeRunsDir(), time.Now())
	if removed > 0 {
		slog.Info("stacks: removed stale compose snapshots", "count", removed)
	}
}

// sweepComposeRuns deletes the stale run-* folders under parent and returns how many it removed.
func sweepComposeRuns(parent string, now time.Time) int {
	entries, err := os.ReadDir(parent)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("stacks: compose snapshot sweep skipped", "path", parent, "error", err)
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
			slog.Warn("stacks: removing a stale compose snapshot failed", "path", path, "error", err)
			continue
		}
		removed++
	}
	return removed
}
