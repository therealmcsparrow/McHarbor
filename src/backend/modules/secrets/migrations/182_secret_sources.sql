-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_sources (
    id                    VARCHAR(40) PRIMARY KEY,
    name                  TEXT NOT NULL UNIQUE,
    provider_type         TEXT NOT NULL,
    environment_id        TEXT,
    config                TEXT NOT NULL DEFAULT '{}',
    credentials_secret_id TEXT NOT NULL,
    mode                  TEXT NOT NULL DEFAULT 'copy' CHECK (mode IN ('copy', 'cache', 'live')),
    cache_ttl_seconds     INTEGER NOT NULL DEFAULT 300,
    last_test_at          TEXT,
    last_test_ok          INTEGER,
    last_test_code        TEXT,
    created_by            TEXT NOT NULL DEFAULT '',
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS secret_source_copies (
    source_id  VARCHAR(40) NOT NULL REFERENCES secret_sources(id) ON DELETE CASCADE,
    ref        VARCHAR(160) NOT NULL,
    value      TEXT NOT NULL,
    synced_at  TEXT NOT NULL,
    PRIMARY KEY (source_id, ref)
);

CREATE TABLE IF NOT EXISTS secret_source_approvals (
    source_id      VARCHAR(40) NOT NULL REFERENCES secret_sources(id) ON DELETE CASCADE,
    ref            VARCHAR(160) NOT NULL,
    resource_type  VARCHAR(32) NOT NULL,
    resource_id    VARCHAR(96) NOT NULL,
    environment_id VARCHAR(40) NOT NULL DEFAULT '',
    approved_by    TEXT NOT NULL,
    approved_at    TEXT NOT NULL,
    PRIMARY KEY (source_id, ref, resource_type, resource_id, environment_id)
);

CREATE INDEX IF NOT EXISTS idx_secret_source_approvals_resource
    ON secret_source_approvals (resource_type, resource_id);
