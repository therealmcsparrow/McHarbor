-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE plugin_addon_compute_data_root_moves ADD COLUMN started_guests TEXT NOT NULL DEFAULT '[]';
