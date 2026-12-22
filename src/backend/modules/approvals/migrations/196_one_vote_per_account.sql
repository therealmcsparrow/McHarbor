-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE approval_rules ADD COLUMN one_vote_per_account INTEGER NOT NULL DEFAULT 1;
ALTER TABLE approval_requests ADD COLUMN one_vote_per_account INTEGER NOT NULL DEFAULT 1;
