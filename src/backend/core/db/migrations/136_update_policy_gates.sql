-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE update_policies ADD COLUMN min_image_age_hours INTEGER NOT NULL DEFAULT 0;
ALTER TABLE update_policies ADD COLUMN scan_gate TEXT NOT NULL DEFAULT 'off';

ALTER TABLE update_history ADD COLUMN environment_id TEXT;
ALTER TABLE update_history ADD COLUMN reason TEXT;
ALTER TABLE update_history ADD COLUMN detail TEXT;
