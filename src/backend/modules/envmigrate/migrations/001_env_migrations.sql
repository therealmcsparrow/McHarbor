-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS env_migrations (
    id                   TEXT PRIMARY KEY,
    source_env           TEXT NOT NULL,
    target_env           TEXT NOT NULL,
    mode                 TEXT NOT NULL DEFAULT 'per_stack' CHECK(mode IN ('per_stack','window')),
    status               TEXT NOT NULL DEFAULT 'planned'
                         CHECK(status IN ('planned','running','paused','done','rolled_back','failed','cancelled')),
    auto_rollback        INTEGER NOT NULL DEFAULT 1,
    deep_verify          INTEGER NOT NULL DEFAULT 0,
    plan                 TEXT NOT NULL,
    created_by           TEXT,
    created_by_name      TEXT,
    created_at           TEXT NOT NULL,
    started_by           TEXT,
    started_by_name      TEXT,
    started_at           TEXT,
    finished_at          TEXT,
    committed_containers TEXT,
    committed_volumes    TEXT,
    op_lock              TEXT,
    op_lock_beat         BIGINT,
    source_touched       INTEGER NOT NULL DEFAULT 0,
    last_error           TEXT
);
CREATE INDEX IF NOT EXISTS idx_env_migrations_source ON env_migrations(source_env);
CREATE INDEX IF NOT EXISTS idx_env_migrations_target ON env_migrations(target_env);
CREATE INDEX IF NOT EXISTS idx_env_migrations_status ON env_migrations(status);

CREATE TABLE IF NOT EXISTS env_migration_items (
    id           TEXT PRIMARY KEY,
    migration_id TEXT NOT NULL REFERENCES env_migrations(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK(kind IN ('stack','container','volume','folder','secret','image')),
    ref          TEXT NOT NULL,
    group_key    TEXT NOT NULL DEFAULT '',
    position     INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'pending',
    bytes_total  INTEGER NOT NULL DEFAULT 0,
    bytes_done   INTEGER NOT NULL DEFAULT 0,
    src_files    INTEGER NOT NULL DEFAULT 0,
    dst_files    INTEGER NOT NULL DEFAULT 0,
    verify       TEXT NOT NULL DEFAULT '{}',
    error        TEXT,
    started_at   TEXT,
    finished_at  TEXT
);
CREATE INDEX IF NOT EXISTS idx_env_migration_items_migration ON env_migration_items(migration_id);
