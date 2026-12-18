-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE encryption_keys ADD COLUMN clean_since TEXT;

ALTER TABLE encryption_rekey_runs ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE encryption_rekey_runs ADD COLUMN skipped_tables INTEGER NOT NULL DEFAULT 0;
ALTER TABLE encryption_rekey_runs ADD COLUMN active_slot TEXT NOT NULL DEFAULT '';

UPDATE encryption_rekey_runs SET active_slot = id;

CREATE UNIQUE INDEX IF NOT EXISTS ux_encryption_rekey_runs_active_slot ON encryption_rekey_runs(active_slot);

ALTER TABLE encryption_rekey_progress ADD COLUMN finished_at TEXT;
