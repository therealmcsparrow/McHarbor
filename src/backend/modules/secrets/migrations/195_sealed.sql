-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_backup_keys (
    id             VARCHAR(40) PRIMARY KEY,
    key_id         VARCHAR(100) NOT NULL UNIQUE,
    passphrase_enc TEXT NOT NULL,
    created_by     VARCHAR(64) NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    active         INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sealed_storage_envs (
    env_id         VARCHAR(64) PRIMARY KEY,
    mode           VARCHAR(16) NOT NULL DEFAULT 'plain',
    root           TEXT NOT NULL DEFAULT '',
    verified_state VARCHAR(32) NOT NULL DEFAULT '',
    verified_at    TEXT NOT NULL DEFAULT '',
    updated_by     VARCHAR(64) NOT NULL DEFAULT '',
    updated_at     TEXT NOT NULL
);
