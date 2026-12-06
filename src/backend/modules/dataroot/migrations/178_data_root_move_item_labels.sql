-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE data_root_move_items ADD COLUMN label_ns TEXT NOT NULL DEFAULT '';
ALTER TABLE data_root_move_items ADD COLUMN label_key TEXT NOT NULL DEFAULT '';
