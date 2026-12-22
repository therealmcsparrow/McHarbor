-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE seal_config ADD COLUMN revision INTEGER NOT NULL DEFAULT 0;
