-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE build_definitions ADD COLUMN builder TEXT NOT NULL DEFAULT 'dockerfile';
