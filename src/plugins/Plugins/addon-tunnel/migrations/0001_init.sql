-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_tunnel_tunnels (
    id               TEXT PRIMARY KEY,
    environment_id   TEXT NOT NULL,
    name             TEXT NOT NULL,
    provider         TEXT NOT NULL,
    placement        TEXT NOT NULL,
    stack            TEXT NOT NULL DEFAULT '',
    network          TEXT NOT NULL DEFAULT '',
    token_secret     TEXT NOT NULL,
    api_token_secret TEXT NOT NULL DEFAULT '',
    account_id       TEXT NOT NULL DEFAULT '',
    cf_tunnel_id     TEXT NOT NULL DEFAULT '',
    zone_id          TEXT NOT NULL DEFAULT '',
    zone_name        TEXT NOT NULL DEFAULT '',
    node_name        TEXT NOT NULL DEFAULT '',
    tailnet_domain   TEXT NOT NULL DEFAULT '',
    container        TEXT NOT NULL,
    last_error       TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (environment_id, name)
);

CREATE TABLE IF NOT EXISTS plugin_addon_tunnel_exposures (
    id          TEXT PRIMARY KEY,
    tunnel_id   TEXT NOT NULL,
    hostname    TEXT NOT NULL,
    target      TEXT NOT NULL,
    port        INTEGER NOT NULL,
    listen_port INTEGER NOT NULL DEFAULT 0,
    funnel      INTEGER NOT NULL DEFAULT 0,
    managed_by  TEXT NOT NULL DEFAULT '',
    last_error  TEXT NOT NULL DEFAULT '',
    dns_record_id TEXT NOT NULL DEFAULT '',
    container   TEXT NOT NULL DEFAULT '',
    suspended   INTEGER NOT NULL DEFAULT 0,
    suspended_at TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    UNIQUE (tunnel_id, hostname, listen_port)
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_tunnel_tunnels_env ON plugin_addon_tunnel_tunnels (environment_id);
CREATE INDEX IF NOT EXISTS idx_plugin_addon_tunnel_exposures_tunnel ON plugin_addon_tunnel_exposures (tunnel_id);
