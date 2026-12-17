-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS image_cleanup_schedules (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL UNIQUE REFERENCES environments(id) ON DELETE CASCADE,
    enabled INTEGER NOT NULL DEFAULT 1,
    cron TEXT NOT NULL,
    older_than_days INTEGER NOT NULL DEFAULT 14,
    keep_labels TEXT NOT NULL DEFAULT '[]',
    dangling_only INTEGER NOT NULL DEFAULT 0,
    last_run_at TEXT NOT NULL DEFAULT '',
    last_result TEXT NOT NULL DEFAULT '',
    next_run_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_image_cleanup_schedules_due ON image_cleanup_schedules (enabled, next_run_at);
