-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_compute_data_roots (
    environment_id  TEXT PRIMARY KEY,
    data_root       TEXT NOT NULL,
    previous_root   TEXT,
    move_id         TEXT,
    state           TEXT NOT NULL,
    reason          TEXT,
    last_error      TEXT,
    updated_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plugin_addon_compute_data_root_moves (
    id              TEXT PRIMARY KEY,
    environment_id  TEXT NOT NULL,
    move_id         TEXT,
    state           TEXT NOT NULL,
    data_root       TEXT NOT NULL,
    vm_from         TEXT,
    ct_from         TEXT,
    image_from      TEXT,
    vm_to           TEXT,
    ct_to           TEXT,
    image_to        TEXT,
    stopped_guests  TEXT NOT NULL DEFAULT '[]',
    grace_hours     INTEGER NOT NULL DEFAULT 24,
    switched_at     TEXT,
    healthy_since   TEXT,
    healthy_at      TEXT,
    delete_after    TEXT,
    reason          TEXT,
    error           TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_compute_data_root_moves_env
    ON plugin_addon_compute_data_root_moves(environment_id, created_at);
