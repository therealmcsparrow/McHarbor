-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS encryption_master_changes (
    id           TEXT PRIMARY KEY,
    mode         TEXT NOT NULL,
    status       TEXT NOT NULL,
    master_check TEXT NOT NULL,
    created_by   TEXT NOT NULL DEFAULT '',
    finished_at  TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at   TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);

CREATE TABLE IF NOT EXISTS encryption_master_nodes (
    id         TEXT PRIMARY KEY,
    change_id  TEXT NOT NULL,
    state      TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_master_prepare', 'encryptionkeys', 'encryption.master_prepare', 'warning',
        'A new master key was made and the stored data was prepared for it')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_master_cancel', 'encryptionkeys', 'encryption.master_cancel', 'warning',
        'A prepared master key change was cancelled; the old key stays')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_master_changed', 'encryptionkeys', 'encryption.master_changed', 'warning',
        'Every server runs on the new master key')
ON CONFLICT(action) DO NOTHING;
