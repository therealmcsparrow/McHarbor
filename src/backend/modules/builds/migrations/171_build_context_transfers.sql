-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS build_context_transfers (
    id TEXT PRIMARY KEY,
    token_hash TEXT NOT NULL,
    run_id TEXT NOT NULL,
    node_id TEXT NOT NULL DEFAULT '',
    expires_at INTEGER NOT NULL,
    used_at INTEGER,
    consumed_by TEXT NOT NULL DEFAULT '',
    relayed_at INTEGER,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_build_context_transfers_run ON build_context_transfers(run_id);
CREATE INDEX IF NOT EXISTS idx_build_context_transfers_expires ON build_context_transfers(expires_at);
