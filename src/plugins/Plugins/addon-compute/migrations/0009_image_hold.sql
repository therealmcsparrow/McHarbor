-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE plugin_addon_compute_image_cache ADD COLUMN hold_reason TEXT;
ALTER TABLE plugin_addon_compute_image_cache ADD COLUMN expected_checksum TEXT;
ALTER TABLE plugin_addon_compute_image_cache ADD COLUMN actual_checksum TEXT;
