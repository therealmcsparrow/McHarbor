-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE approval_requests ADD COLUMN redeem_window_seconds INTEGER NOT NULL DEFAULT 0;
ALTER TABLE approval_requests ADD COLUMN approver_principals TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN subject_fingerprint TEXT NOT NULL DEFAULT '';
