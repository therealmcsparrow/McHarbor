-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_groups (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    environment_ids     TEXT NOT NULL DEFAULT '[]',
    mode                TEXT NOT NULL DEFAULT 'recommend',
    window_cron         TEXT NOT NULL DEFAULT '',
    enabled             INTEGER NOT NULL DEFAULT 1,
    imbalance_threshold REAL NOT NULL DEFAULT 10,
    max_moves           INTEGER NOT NULL DEFAULT 3,
    cpu_weight_pct      INTEGER NOT NULL DEFAULT 50,
    last_run_at         TEXT,
    next_run_at         TEXT,
    last_error          TEXT,
    updated_by          TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_rules (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL,
    vm_ids     TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_kvm_balance_rules_group
    ON plugin_addon_kvm_balance_rules(group_id);

CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_moves (
    id           TEXT PRIMARY KEY,
    group_id     TEXT NOT NULL DEFAULT '',
    vm_id        TEXT NOT NULL,
    vm_name      TEXT NOT NULL,
    from_env     TEXT NOT NULL,
    to_env       TEXT NOT NULL,
    triggered_by TEXT NOT NULL,
    reason       TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL,
    error        TEXT,
    score_before REAL NOT NULL DEFAULT 0,
    score_after  REAL NOT NULL DEFAULT 0,
    actor        TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_kvm_balance_moves_group
    ON plugin_addon_kvm_balance_moves(group_id, created_at);
