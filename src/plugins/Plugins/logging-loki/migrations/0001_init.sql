-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_logging_loki_store (
    id                 INTEGER PRIMARY KEY CHECK (id = 1),
    mode               TEXT NOT NULL,
    environment_id     TEXT NOT NULL DEFAULT '',
    url                TEXT NOT NULL,
    upstream_url       TEXT NOT NULL DEFAULT '',
    tls_cert           TEXT NOT NULL DEFAULT '',
    tls_key_sealed     TEXT NOT NULL DEFAULT '',
    host_port          INTEGER NOT NULL DEFAULT 0,
    auth_kind          TEXT NOT NULL DEFAULT 'none',
    auth_secret        TEXT NOT NULL DEFAULT '',
    auth_sealed        TEXT NOT NULL DEFAULT '',
    read_token_sealed  TEXT NOT NULL DEFAULT '',
    tenant_mode        TEXT NOT NULL DEFAULT 'per_environment',
    loki_digest        TEXT NOT NULL DEFAULT '',
    gateway_digest     TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL,
    last_error         TEXT NOT NULL DEFAULT '',
    updated_at         TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plugin_logging_loki_shippers (
    environment_id     TEXT PRIMARY KEY,
    kind               TEXT NOT NULL,
    target             TEXT NOT NULL DEFAULT '',
    container_id       TEXT NOT NULL DEFAULT '',
    push_token_hash    TEXT NOT NULL DEFAULT '',
    push_token_sealed  TEXT NOT NULL DEFAULT '',
    shared_ack_by      TEXT NOT NULL DEFAULT '',
    shared_ack_at      TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL,
    last_error         TEXT NOT NULL DEFAULT '',
    updated_at         TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plugin_logging_loki_tenants (
    environment_id     TEXT PRIMARY KEY,
    retention_days     INTEGER NOT NULL DEFAULT 30 CHECK (retention_days BETWEEN 1 AND 400),
    ingest_rate_mb     INTEGER NOT NULL DEFAULT 4 CHECK (ingest_rate_mb BETWEEN 1 AND 100),
    updated_at         TEXT NOT NULL
);
