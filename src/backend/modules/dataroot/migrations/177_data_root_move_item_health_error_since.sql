-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE data_root_move_items ADD COLUMN health_error_since TEXT NOT NULL DEFAULT '';
