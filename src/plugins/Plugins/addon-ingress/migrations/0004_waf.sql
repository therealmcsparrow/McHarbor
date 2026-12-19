-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE plugin_addon_ingress_routes ADD COLUMN waf_mode TEXT NOT NULL DEFAULT 'off';

CREATE TABLE IF NOT EXISTS plugin_addon_ingress_waf_settings (
    environment_id    TEXT PRIMARY KEY,
    paranoia_level    INTEGER NOT NULL DEFAULT 1,
    inbound_threshold INTEGER NOT NULL DEFAULT 5,
    request_body_limit_mib INTEGER NOT NULL DEFAULT 32,
    image_switched_at TEXT NOT NULL DEFAULT '',
    updated_by        TEXT NOT NULL DEFAULT '',
    updated_at        TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plugin_addon_ingress_waf_exclusions (
    id          TEXT PRIMARY KEY,
    route_id    VARCHAR(191) NOT NULL REFERENCES plugin_addon_ingress_routes (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    rule_id     INTEGER NOT NULL,
    target_kind TEXT NOT NULL DEFAULT '',
    target_name TEXT NOT NULL DEFAULT '',
    note        TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_ingress_waf_exclusions_route ON plugin_addon_ingress_waf_exclusions (route_id);

CREATE TABLE IF NOT EXISTS plugin_addon_ingress_waf_events (
    id             TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL,
    route_id       TEXT NOT NULL DEFAULT '',
    host           TEXT NOT NULL DEFAULT '',
    path           TEXT NOT NULL DEFAULT '',
    rule_id        INTEGER NOT NULL,
    message        TEXT NOT NULL DEFAULT '',
    severity       TEXT NOT NULL DEFAULT '',
    action         TEXT NOT NULL,
    client_net     TEXT NOT NULL DEFAULT '',
    at             VARCHAR(64) NOT NULL,
    event_key      TEXT NOT NULL,
    UNIQUE (environment_id, event_key)
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_ingress_waf_events_env_at ON plugin_addon_ingress_waf_events (environment_id, at);

CREATE TABLE IF NOT EXISTS plugin_addon_ingress_waf_cursor (
    environment_id TEXT PRIMARY KEY,
    since          TEXT NOT NULL DEFAULT '',
    lease_owner    TEXT NOT NULL DEFAULT '',
    lease_until    TEXT NOT NULL DEFAULT ''
);
