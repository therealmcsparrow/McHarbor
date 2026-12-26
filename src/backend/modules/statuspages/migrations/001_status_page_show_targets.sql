-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE status_pages ADD COLUMN show_targets INTEGER NOT NULL DEFAULT 0;
