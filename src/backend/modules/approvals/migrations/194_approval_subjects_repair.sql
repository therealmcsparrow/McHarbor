-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

-- mcharbor:add-column-if-missing
ALTER TABLE approval_requests ADD COLUMN redeem_window_seconds INTEGER NOT NULL DEFAULT 0;
-- mcharbor:add-column-if-missing
ALTER TABLE approval_requests ADD COLUMN approver_principals TEXT NOT NULL DEFAULT '';
-- mcharbor:add-column-if-missing
ALTER TABLE approval_requests ADD COLUMN subject_fingerprint TEXT NOT NULL DEFAULT '';
