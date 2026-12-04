-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE build_runs ADD COLUMN sbom_id TEXT NOT NULL DEFAULT '';
ALTER TABLE build_runs ADD COLUMN sbom_error TEXT NOT NULL DEFAULT '';
ALTER TABLE build_runs ADD COLUMN redeploy_report TEXT NOT NULL DEFAULT '[]';
ALTER TABLE build_definitions ADD COLUMN redeploy_stacks INTEGER NOT NULL DEFAULT 0;
