-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE approval_requests ADD COLUMN step_up_scope TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN replay_token_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN replay_token_expires_at TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN replay_token_used_at TEXT NOT NULL DEFAULT '';
