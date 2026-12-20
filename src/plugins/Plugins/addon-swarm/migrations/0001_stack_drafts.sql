-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_swarm_stack_drafts (
    id             TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL,
    name           TEXT NOT NULL,
    compose        TEXT NOT NULL,
    env_enc        TEXT NOT NULL DEFAULT '',
    origin         TEXT NOT NULL DEFAULT '',
    created_by     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    UNIQUE (environment_id, name)
);
