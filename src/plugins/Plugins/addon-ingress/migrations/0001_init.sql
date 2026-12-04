-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_ingress_controllers (
    id               TEXT PRIMARY KEY,
    environment_id   TEXT NOT NULL UNIQUE,
    acme_email       TEXT NOT NULL DEFAULT '',
    image            TEXT NOT NULL,
    last_good_config TEXT NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plugin_addon_ingress_routes (
    id             TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL,
    host           TEXT NOT NULL,
    path_prefix    TEXT NOT NULL DEFAULT '',
    strip_prefix   INTEGER NOT NULL DEFAULT 0,
    target         TEXT NOT NULL,
    port           INTEGER NOT NULL,
    redirect_https INTEGER NOT NULL DEFAULT 1,
    auth_user      TEXT NOT NULL DEFAULT '',
    auth_hash      TEXT NOT NULL DEFAULT '',
    allow_ips      TEXT NOT NULL DEFAULT '[]',
    last_error     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (environment_id, host, path_prefix)
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_ingress_routes_env ON plugin_addon_ingress_routes (environment_id);
