-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS build_builders (
    id              TEXT PRIMARY KEY,
    environment_id  TEXT NOT NULL UNIQUE REFERENCES environments(id) ON DELETE CASCADE,
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS build_definitions (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL UNIQUE,
    repo_url            TEXT NOT NULL,
    git_ref             TEXT NOT NULL DEFAULT 'main',
    git_username        TEXT NOT NULL DEFAULT '',
    git_token_ref       TEXT NOT NULL DEFAULT '',
    context_path        TEXT NOT NULL DEFAULT '.',
    dockerfile_path     TEXT NOT NULL DEFAULT 'Dockerfile',
    build_target        TEXT NOT NULL DEFAULT '',
    build_args          TEXT NOT NULL DEFAULT '{}',
    platforms           TEXT NOT NULL DEFAULT '[]',
    tag_templates       TEXT NOT NULL DEFAULT '[]',
    repository          TEXT NOT NULL,
    push                INTEGER NOT NULL DEFAULT 1,
    no_cache            INTEGER NOT NULL DEFAULT 0,
    builder_env_id      TEXT REFERENCES environments(id) ON DELETE SET NULL,
    schedule            TEXT NOT NULL DEFAULT '',
    schedule_enabled    INTEGER NOT NULL DEFAULT 0,
    webhook_secret      TEXT NOT NULL DEFAULT '',
    last_run_at         TEXT,
    last_status         TEXT NOT NULL DEFAULT '',
    created_by          TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_build_definitions_builder_env ON build_definitions(builder_env_id);

CREATE TABLE IF NOT EXISTS build_runs (
    id                TEXT PRIMARY KEY,
    definition_id     TEXT NOT NULL REFERENCES build_definitions(id) ON DELETE CASCADE,
    environment_id    TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'queued',
    trigger_kind      TEXT NOT NULL DEFAULT 'manual',
    git_ref           TEXT NOT NULL DEFAULT '',
    commit_sha        TEXT NOT NULL DEFAULT '',
    image_refs        TEXT NOT NULL DEFAULT '[]',
    image_digest      TEXT NOT NULL DEFAULT '',
    error             TEXT NOT NULL DEFAULT '',
    log               TEXT NOT NULL DEFAULT '',
    cancel_requested  INTEGER NOT NULL DEFAULT 0,
    started_by        TEXT NOT NULL DEFAULT '',
    started_at        TEXT,
    finished_at       TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_build_runs_definition ON build_runs(definition_id, created_at);
CREATE INDEX IF NOT EXISTS idx_build_runs_status ON build_runs(status);
