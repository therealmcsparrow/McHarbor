-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE environment_data_roots ADD COLUMN check_fs_type TEXT NOT NULL DEFAULT '';
ALTER TABLE environment_data_roots ADD COLUMN check_free_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE environment_data_roots ADD COLUMN checked_at TEXT NOT NULL DEFAULT '';
