-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS encryption_keys (
    id           TEXT PRIMARY KEY,
    kid          TEXT NOT NULL UNIQUE,
    kind         TEXT NOT NULL,
    wrapped      TEXT NOT NULL,
    state        TEXT NOT NULL,
    active_slot  TEXT NOT NULL UNIQUE,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    activated_at TEXT,
    retired_at   TEXT
);

CREATE INDEX IF NOT EXISTS idx_encryption_keys_state ON encryption_keys(state);

CREATE TABLE IF NOT EXISTS encryption_rekey_runs (
    id                 TEXT PRIMARY KEY,
    status             TEXT NOT NULL,
    total              INTEGER NOT NULL DEFAULT 0,
    done               INTEGER NOT NULL DEFAULT 0,
    failed             INTEGER NOT NULL DEFAULT 0,
    plugin_unconverted INTEGER NOT NULL DEFAULT 0,
    started_at         TEXT NOT NULL,
    finished_at        TEXT,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_encryption_rekey_runs_status ON encryption_rekey_runs(status);

CREATE TABLE IF NOT EXISTS encryption_rekey_progress (
    id          TEXT PRIMARY KEY,
    run_id      TEXT NOT NULL REFERENCES encryption_rekey_runs(id) ON DELETE CASCADE,
    table_name  TEXT NOT NULL,
    column_name TEXT NOT NULL,
    last_row_id TEXT NOT NULL DEFAULT '',
    done        INTEGER NOT NULL DEFAULT 0,
    failed      INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_encryption_rekey_progress_run_column ON encryption_rekey_progress(run_id, table_name, column_name);
