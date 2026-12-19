-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE secrets ADD COLUMN expires_at VARCHAR(40);
ALTER TABLE secrets ADD COLUMN rotate_every_days INTEGER;

CREATE INDEX IF NOT EXISTS idx_secrets_expires_at ON secrets (expires_at);

CREATE TABLE IF NOT EXISTS secret_tags (
    id         TEXT PRIMARY KEY,
    secret_id  TEXT NOT NULL REFERENCES secrets(id) ON DELETE CASCADE,
    tag        TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (secret_id, tag)
);

CREATE INDEX IF NOT EXISTS idx_secret_tags_tag ON secret_tags (tag);

CREATE TABLE IF NOT EXISTS secret_folders (
    id         TEXT PRIMARY KEY,
    path       TEXT NOT NULL UNIQUE,
    path_key   VARCHAR(64) NOT NULL UNIQUE,
    created_by TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS secret_folder_grants (
    id             TEXT PRIMARY KEY,
    folder_id      TEXT NOT NULL REFERENCES secret_folders(id) ON DELETE CASCADE,
    principal_type TEXT NOT NULL CHECK (principal_type IN ('role', 'user')),
    principal_id   TEXT NOT NULL,
    action         TEXT NOT NULL CHECK (action IN ('view', 'use', 'manage', 'reveal')),
    created_by     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (folder_id, principal_type, principal_id, action)
);
