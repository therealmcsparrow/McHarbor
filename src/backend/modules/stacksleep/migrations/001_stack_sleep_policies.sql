-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS stack_sleep_policies (
    id               TEXT PRIMARY KEY,
    stack_name       TEXT NOT NULL UNIQUE,
    environment_id   TEXT NOT NULL DEFAULT '',
    enabled          INTEGER NOT NULL DEFAULT 0,
    idle_minutes     INTEGER NOT NULL DEFAULT 15,
    hold_seconds     INTEGER NOT NULL DEFAULT 60,
    wake_url         TEXT NOT NULL DEFAULT '',
    state            TEXT NOT NULL DEFAULT 'awake',
    token_hash       TEXT NOT NULL DEFAULT '',
    request_counter  REAL NOT NULL DEFAULT 0,
    counter_seen     INTEGER NOT NULL DEFAULT 0,
    last_request_at  TEXT NOT NULL DEFAULT '',
    slept_at         TEXT NOT NULL DEFAULT '',
    woke_at          TEXT NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    updated_by       TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_stack_sleep_policies_enabled ON stack_sleep_policies(enabled);
CREATE INDEX IF NOT EXISTS idx_stack_sleep_policies_token ON stack_sleep_policies(token_hash);
