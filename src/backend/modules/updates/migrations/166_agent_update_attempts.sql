-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS agent_update_attempts (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL UNIQUE,
    version TEXT NOT NULL,
    node_id TEXT NOT NULL DEFAULT '',
    attempted_at INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
