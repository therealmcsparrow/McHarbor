-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS stack_vault_nudge_dismissals (
    stack_id     TEXT NOT NULL REFERENCES stacks(id) ON DELETE CASCADE,
    env_key      TEXT NOT NULL,
    value_hash   TEXT NOT NULL,
    dismissed_by TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    PRIMARY KEY (stack_id, env_key)
);
