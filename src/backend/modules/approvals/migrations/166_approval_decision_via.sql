-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE approval_decisions ADD COLUMN via_id TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_decisions ADD COLUMN via_name TEXT NOT NULL DEFAULT '';
