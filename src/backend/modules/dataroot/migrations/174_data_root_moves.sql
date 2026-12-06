-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS data_root_moves (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
    from_root TEXT NOT NULL,
    to_root TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'waiting', 'done', 'failed', 'cancelled')),
    grace_hours INTEGER NOT NULL DEFAULT 24 CHECK (grace_hours >= 0 AND grace_hours <= 720),
    requested_by TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    finished_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_data_root_moves_environment ON data_root_moves (environment_id, state);

CREATE TABLE IF NOT EXISTS data_root_move_items (
    id TEXT PRIMARY KEY,
    move_id TEXT NOT NULL REFERENCES data_root_moves(id) ON DELETE CASCADE,
    environment_id TEXT NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL DEFAULT 0,
    kind TEXT NOT NULL,
    ref TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    old_path TEXT NOT NULL,
    new_path TEXT NOT NULL,
    bytes INTEGER NOT NULL DEFAULT 0,
    phase TEXT NOT NULL DEFAULT 'pending' CHECK (phase IN ('pending', 'stopping', 'copied', 'verified', 'switching', 'switched', 'healthy', 'grace', 'backing_up', 'deleting', 'done', 'rolled_back', 'kept', 'failed')),
    health_until TEXT NOT NULL DEFAULT '',
    delete_after TEXT NOT NULL DEFAULT '',
    backup_run_id TEXT NOT NULL DEFAULT '',
    manifest_sha256 TEXT NOT NULL DEFAULT '',
    error_code TEXT NOT NULL DEFAULT '',
    error_detail TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_data_root_move_items_move ON data_root_move_items (move_id, seq);
CREATE INDEX IF NOT EXISTS idx_data_root_move_items_environment ON data_root_move_items (environment_id);
CREATE INDEX IF NOT EXISTS idx_data_root_move_items_due ON data_root_move_items (phase, delete_after);
