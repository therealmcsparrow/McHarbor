-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_catalog_trust (
    id TEXT PRIMARY KEY,
    source_url TEXT NOT NULL UNIQUE,
    root_json TEXT NOT NULL DEFAULT '',
    root_version INTEGER NOT NULL DEFAULT 0,
    timestamp_version INTEGER NOT NULL DEFAULT 0,
    timestamp_json TEXT NOT NULL DEFAULT '',
    index_version INTEGER NOT NULL DEFAULT 0,
    snapshot_json TEXT NOT NULL DEFAULT '',
    index_expires TEXT NOT NULL DEFAULT '',
    index_sha256 TEXT NOT NULL DEFAULT '',
    index_json TEXT NOT NULL DEFAULT '',
    last_reason TEXT NOT NULL DEFAULT '',
    accepted_at TEXT NOT NULL DEFAULT '',
    checked_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
