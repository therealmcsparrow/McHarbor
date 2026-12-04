-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE maintenance_state ADD COLUMN drained_by_id TEXT NOT NULL DEFAULT '';
ALTER TABLE maintenance_state ADD COLUMN drained_by_name TEXT NOT NULL DEFAULT '';
