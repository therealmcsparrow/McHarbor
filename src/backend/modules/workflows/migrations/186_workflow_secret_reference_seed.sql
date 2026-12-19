-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS workflows_secret_reference_seed (
    id TEXT PRIMARY KEY,
    claimed_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO workflows_secret_reference_seed (id, created_at, updated_at) VALUES ('pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
