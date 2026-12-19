-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS leak_scan_runs (
    id            TEXT PRIMARY KEY,
    trigger_kind  VARCHAR(16) NOT NULL DEFAULT 'schedule',
    started_by    TEXT NOT NULL DEFAULT '',
    started_at    TEXT NOT NULL,
    finished_at   TEXT,
    status        VARCHAR(16) NOT NULL DEFAULT 'queued',
    claimed_by    TEXT NOT NULL DEFAULT '',
    bytes_scanned INTEGER NOT NULL DEFAULT 0,
    findings_new  INTEGER NOT NULL DEFAULT 0,
    partial       INTEGER NOT NULL DEFAULT 0,
    remainder     TEXT NOT NULL DEFAULT '',
    error         TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_leak_scan_runs_started ON leak_scan_runs (started_at);
CREATE INDEX IF NOT EXISTS idx_leak_scan_runs_status ON leak_scan_runs (status, updated_at);

CREATE TABLE IF NOT EXISTS leak_scan_sources (
    id             TEXT PRIMARY KEY,
    kind           VARCHAR(32) NOT NULL,
    environment_id TEXT REFERENCES environments(id) ON DELETE CASCADE,
    enabled        INTEGER NOT NULL DEFAULT 1,
    max_bytes      INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_leak_scan_sources_kind_env ON leak_scan_sources (kind, COALESCE(environment_id, ''));
CREATE INDEX IF NOT EXISTS idx_leak_scan_sources_env ON leak_scan_sources (environment_id);

CREATE TABLE IF NOT EXISTS leak_scan_cursors (
    id           TEXT PRIMARY KEY,
    kind         VARCHAR(32) NOT NULL,
    resource_key TEXT NOT NULL,
    cursor       TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    UNIQUE (kind, resource_key)
);

CREATE TABLE IF NOT EXISTS leak_scan_settings (
    id         TEXT PRIMARY KEY,
    cron       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS leak_findings (
    id             TEXT PRIMARY KEY,
    dedupe_key     VARCHAR(64) NOT NULL UNIQUE,
    secret_id      TEXT REFERENCES secrets(id) ON DELETE CASCADE,
    source_id      TEXT NOT NULL DEFAULT '',
    external_ref   TEXT NOT NULL DEFAULT '',
    secret_version INTEGER NOT NULL,
    variant        VARCHAR(16) NOT NULL,
    kind           VARCHAR(32) NOT NULL,
    environment_id TEXT NOT NULL DEFAULT '',
    resource_type  VARCHAR(32) NOT NULL DEFAULT '',
    resource_id    TEXT NOT NULL DEFAULT '',
    resource_name  TEXT NOT NULL DEFAULT '',
    location       TEXT NOT NULL DEFAULT '{}',
    class          VARCHAR(16) NOT NULL CHECK (class IN ('leak', 'delivered', 'old_value')),
    status         VARCHAR(16) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'acknowledged', 'resolved')),
    history        INTEGER NOT NULL DEFAULT 0,
    first_seen     TEXT NOT NULL,
    last_seen      TEXT NOT NULL,
    ack_by         TEXT NOT NULL DEFAULT '',
    ack_reason     TEXT NOT NULL DEFAULT '',
    ack_at         TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_leak_findings_secret ON leak_findings (secret_id);
CREATE INDEX IF NOT EXISTS idx_leak_findings_status ON leak_findings (status, environment_id);
CREATE INDEX IF NOT EXISTS idx_leak_findings_kind ON leak_findings (kind, status);
