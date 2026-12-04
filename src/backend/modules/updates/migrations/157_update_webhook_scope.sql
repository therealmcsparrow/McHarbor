-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE update_webhooks ADD COLUMN policy_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE update_webhooks ADD COLUMN environment_ids TEXT NOT NULL DEFAULT '[]';
