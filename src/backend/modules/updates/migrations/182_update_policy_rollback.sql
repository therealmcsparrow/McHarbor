-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE update_policies ADD COLUMN rollback_on_unhealthy INTEGER NOT NULL DEFAULT 1;
ALTER TABLE update_policies ADD COLUMN health_timeout_seconds INTEGER NOT NULL DEFAULT 120;
ALTER TABLE update_policies ADD COLUMN settle_seconds INTEGER NOT NULL DEFAULT 30;
