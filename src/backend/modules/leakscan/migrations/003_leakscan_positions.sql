-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

DROP TABLE IF EXISTS leak_scan_cursors;

CREATE TABLE IF NOT EXISTS leak_scan_positions (
    id           TEXT PRIMARY KEY,
    kind         VARCHAR(32) NOT NULL,
    resource_key TEXT NOT NULL,
    resume_token TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    UNIQUE (kind, resource_key)
);
