-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE build_definitions ADD COLUMN created_by_id TEXT NOT NULL DEFAULT '';
UPDATE build_definitions SET created_by_id = COALESCE((SELECT u.id FROM users u WHERE u.username = build_definitions.created_by), '');
