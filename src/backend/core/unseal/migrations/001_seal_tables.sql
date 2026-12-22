-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS seal_config (
    id                       TEXT PRIMARY KEY,
    state                    TEXT NOT NULL DEFAULT 'disabled',
    mode                     TEXT NOT NULL DEFAULT '',
    seal_id                  TEXT NOT NULL DEFAULT '',
    master_check             TEXT NOT NULL DEFAULT '',
    share_threshold          INTEGER NOT NULL DEFAULT 0,
    share_count              INTEGER NOT NULL DEFAULT 0,
    share_verifiers          TEXT NOT NULL DEFAULT '',
    seal_generation          INTEGER NOT NULL DEFAULT 0,
    failed_attempts          INTEGER NOT NULL DEFAULT 0,
    locked_until             TEXT NOT NULL DEFAULT '',
    peer_handover            TEXT NOT NULL DEFAULT 'automatic',
    reset_without_passphrase TEXT NOT NULL DEFAULT 'allowed',
    created_at               TEXT NOT NULL,
    updated_at               TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS seal_envelopes (
    id           TEXT PRIMARY KEY,
    seal_id      TEXT NOT NULL,
    kind         TEXT NOT NULL,
    kdf          TEXT NOT NULL DEFAULT '',
    salt         TEXT NOT NULL DEFAULT '',
    wrapped      TEXT NOT NULL,
    label        TEXT NOT NULL DEFAULT '',
    created_by   TEXT NOT NULL DEFAULT '',
    last_used_at TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_seal_envelopes_seal_kind ON seal_envelopes(seal_id, kind);

CREATE TABLE IF NOT EXISTS seal_node_state (
    id               TEXT PRIMARY KEY,
    state            TEXT NOT NULL,
    method           TEXT NOT NULL DEFAULT '',
    reason           TEXT NOT NULL DEFAULT '',
    boot_id          TEXT NOT NULL DEFAULT '',
    build            TEXT NOT NULL DEFAULT '',
    handover_pub     TEXT NOT NULL DEFAULT '',
    handover_mac     TEXT NOT NULL DEFAULT '',
    handover_from    TEXT NOT NULL DEFAULT '',
    handover_pub_from TEXT NOT NULL DEFAULT '',
    handover_payload TEXT NOT NULL DEFAULT '',
    seal_generation  INTEGER NOT NULL DEFAULT 0,
    state_since      TEXT NOT NULL,
    heartbeat_at     TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_seal_node_state_heartbeat ON seal_node_state(heartbeat_at);

CREATE TABLE IF NOT EXISTS seal_share_sessions (
    id                TEXT PRIMARY KEY,
    seal_id           TEXT NOT NULL,
    purpose           TEXT NOT NULL,
    params            TEXT NOT NULL DEFAULT '',
    owner_node_id     TEXT NOT NULL,
    owner_pub         TEXT NOT NULL,
    share_threshold   INTEGER NOT NULL,
    status            TEXT NOT NULL,
    initiator_user_id TEXT NOT NULL DEFAULT '',
    result_payload    TEXT NOT NULL DEFAULT '',
    expires_at        TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_seal_share_sessions_owner ON seal_share_sessions(owner_node_id);
CREATE INDEX IF NOT EXISTS idx_seal_share_sessions_expires ON seal_share_sessions(expires_at);

CREATE TABLE IF NOT EXISTS seal_share_submissions (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES seal_share_sessions(id) ON DELETE CASCADE,
    share_index     INTEGER NOT NULL,
    sender_pub      TEXT NOT NULL,
    payload         TEXT NOT NULL,
    receiving_node  TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_seal_share_submissions_session_index ON seal_share_submissions(session_id, share_index);
