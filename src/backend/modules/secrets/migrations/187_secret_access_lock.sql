-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_access_lock (
    id         TEXT PRIMARY KEY,
    version    INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO secret_access_lock (id, version, created_at, updated_at) VALUES ('folders', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
