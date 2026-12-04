-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE environments ADD COLUMN runtime TEXT NOT NULL DEFAULT 'docker';
ALTER TABLE environments ADD COLUMN runtime_rootless INTEGER NOT NULL DEFAULT 0;
ALTER TABLE environments ADD COLUMN runtime_version TEXT NOT NULL DEFAULT '';
