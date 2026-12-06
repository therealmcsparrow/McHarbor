-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE data_root_moves ADD COLUMN host_self INTEGER NOT NULL DEFAULT 0;

ALTER TABLE data_root_move_items ADD COLUMN backup_plan_ids TEXT NOT NULL DEFAULT '';
