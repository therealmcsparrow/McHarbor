-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS import_sessions (
    id                    TEXT PRIMARY KEY,
    source_kind           TEXT NOT NULL,
    source_label          TEXT NOT NULL DEFAULT '',
    source_environment_id TEXT NOT NULL DEFAULT '',
    version               TEXT NOT NULL DEFAULT '',
    warnings              TEXT NOT NULL DEFAULT '[]',
    tool_running          INTEGER NOT NULL DEFAULT 0,
    endpoints             TEXT NOT NULL DEFAULT '[]',
    created_by            TEXT NOT NULL,
    status                TEXT NOT NULL DEFAULT 'staged',
    expires_at            TEXT NOT NULL,
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_import_sessions_updated ON import_sessions(updated_at);

CREATE TABLE IF NOT EXISTS import_items (
    id                    TEXT PRIMARY KEY,
    session_id            TEXT NOT NULL REFERENCES import_sessions(id) ON DELETE CASCADE,
    kind                  TEXT NOT NULL,
    source_ref            TEXT NOT NULL DEFAULT '',
    original_name         TEXT NOT NULL DEFAULT '',
    name                  TEXT NOT NULL,
    portainer_endpoint    TEXT NOT NULL DEFAULT '',
    target_environment_id TEXT NOT NULL DEFAULT '',
    compose_enc           TEXT NOT NULL DEFAULT '',
    env_enc               TEXT NOT NULL DEFAULT '',
    overrides_enc         TEXT NOT NULL DEFAULT '',
    secret_enc            TEXT NOT NULL DEFAULT '',
    meta                  TEXT NOT NULL DEFAULT '{}',
    notes                 TEXT NOT NULL DEFAULT '[]',
    findings              TEXT NOT NULL DEFAULT '[]',
    choices               TEXT NOT NULL DEFAULT '{}',
    decision              TEXT NOT NULL DEFAULT 'pending',
    result_stack_id       TEXT NOT NULL DEFAULT '',
    result_secrets        TEXT NOT NULL DEFAULT '[]',
    last_error            TEXT NOT NULL DEFAULT '',
    last_error_detail     TEXT NOT NULL DEFAULT '',
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_import_items_session ON import_items(session_id);
