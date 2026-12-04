-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS maintenance_history (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL,
    environment_name TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    ended_at TEXT,
    reason TEXT NOT NULL DEFAULT '',
    started_by_id TEXT NOT NULL DEFAULT '',
    started_by_name TEXT NOT NULL DEFAULT '',
    ended_by TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'manual',
    drained INTEGER NOT NULL DEFAULT 0,
    drain_moved INTEGER NOT NULL DEFAULT 0,
    drain_failed INTEGER NOT NULL DEFAULT 0,
    restore_moved INTEGER NOT NULL DEFAULT 0,
    restore_failed INTEGER NOT NULL DEFAULT 0,
    drain_note TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_maintenance_history_started ON maintenance_history(started_at);
CREATE INDEX IF NOT EXISTS idx_maintenance_history_environment ON maintenance_history(environment_id, started_at);

ALTER TABLE maintenance_state ADD COLUMN history_id TEXT NOT NULL DEFAULT '';
ALTER TABLE maintenance_windows ADD COLUMN drain INTEGER NOT NULL DEFAULT 0;
ALTER TABLE maintenance_windows ADD COLUMN created_by_id TEXT NOT NULL DEFAULT '';
