-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_source_orphans (
    source_name    TEXT NOT NULL,
    ref            TEXT NOT NULL,
    resource_type  TEXT NOT NULL,
    resource_id    TEXT NOT NULL,
    environment_id TEXT NOT NULL DEFAULT '',
    removed_at     TEXT NOT NULL,
    PRIMARY KEY (ref, resource_type, resource_id, environment_id)
);

CREATE INDEX IF NOT EXISTS idx_secret_source_orphans_resource
    ON secret_source_orphans (resource_type, resource_id);
