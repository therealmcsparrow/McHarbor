-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_policies (
    secret_id           TEXT PRIMARY KEY REFERENCES secrets(id) ON DELETE CASCADE,
    reveal_mode         TEXT NOT NULL DEFAULT 'default' CHECK (reveal_mode IN ('default', 'never', 'two_person')),
    reveal_approvers    INTEGER NOT NULL DEFAULT 1 CHECK (reveal_approvers BETWEEN 1 AND 3),
    reveal_principals   TEXT,
    use_principals      TEXT,
    on_expiry           TEXT NOT NULL DEFAULT 'warn' CHECK (on_expiry IN ('warn', 'block')),
    pending             TEXT,
    pending_approval_id TEXT,
    version             INTEGER NOT NULL DEFAULT 0,
    updated_by          TEXT NOT NULL DEFAULT '',
    updated_at          TEXT NOT NULL
);
