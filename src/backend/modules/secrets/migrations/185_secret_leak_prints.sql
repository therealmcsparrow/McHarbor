-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_leak_prints (
    id         TEXT NOT NULL UNIQUE,
    secret_id  TEXT NOT NULL REFERENCES secrets(id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    variant    VARCHAR(16) NOT NULL,
    length     INTEGER NOT NULL,
    anchor     INTEGER NOT NULL,
    digest     VARCHAR(64) NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (secret_id, version, variant)
);

CREATE INDEX IF NOT EXISTS idx_secret_leak_prints_anchor ON secret_leak_prints (anchor);

CREATE TABLE IF NOT EXISTS secret_copy_leak_prints (
    id             TEXT PRIMARY KEY,
    source_id      VARCHAR(40) NOT NULL REFERENCES secret_sources(id) ON DELETE CASCADE,
    ref            VARCHAR(160) NOT NULL,
    environment_id TEXT NOT NULL DEFAULT '',
    variant        VARCHAR(16) NOT NULL,
    length         INTEGER NOT NULL,
    anchor         INTEGER NOT NULL,
    digest         VARCHAR(64) NOT NULL,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (source_id, ref, variant)
);

CREATE INDEX IF NOT EXISTS idx_secret_copy_leak_prints_anchor ON secret_copy_leak_prints (anchor);
