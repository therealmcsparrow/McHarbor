-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS scan_digests (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    environments TEXT NOT NULL DEFAULT '[]',
    channels TEXT NOT NULL DEFAULT '[]',
    severity_floor TEXT NOT NULL DEFAULT 'high',
    include_new INTEGER NOT NULL DEFAULT 1,
    fixable_only INTEGER NOT NULL DEFAULT 0,
    include_totals INTEGER NOT NULL DEFAULT 1,
    include_top_images INTEGER NOT NULL DEFAULT 1,
    top_n INTEGER NOT NULL DEFAULT 10,
    send_when_empty INTEGER NOT NULL DEFAULT 0,
    cron TEXT NOT NULL,
    last_run_at TEXT NOT NULL DEFAULT '',
    last_result TEXT NOT NULL DEFAULT '',
    next_run_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_scan_digests_due ON scan_digests (enabled, next_run_at);
