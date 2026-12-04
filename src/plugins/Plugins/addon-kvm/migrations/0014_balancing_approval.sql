-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_proposals (
    id           TEXT PRIMARY KEY,
    group_id     TEXT NOT NULL,
    group_name   TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'pending',
    triggered_by TEXT NOT NULL DEFAULT '',
    requested_by TEXT NOT NULL DEFAULT '',
    moves        TEXT NOT NULL DEFAULT '[]',
    score_before REAL NOT NULL DEFAULT 0,
    score_after  REAL NOT NULL DEFAULT 0,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_plugin_addon_kvm_balance_proposals_status
    ON plugin_addon_kvm_balance_proposals(status, created_at);

ALTER TABLE plugin_addon_kvm_balance_groups ADD COLUMN require_approval INTEGER NOT NULL DEFAULT 0;
