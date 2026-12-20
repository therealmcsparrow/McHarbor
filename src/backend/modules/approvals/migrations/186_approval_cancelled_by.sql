-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE approval_requests ADD COLUMN cancelled_by TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN cancelled_by_name TEXT NOT NULL DEFAULT '';
