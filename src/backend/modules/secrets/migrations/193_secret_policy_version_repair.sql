-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

-- mcharbor:add-column-if-missing
ALTER TABLE secret_policies ADD COLUMN version INTEGER NOT NULL DEFAULT 0;
