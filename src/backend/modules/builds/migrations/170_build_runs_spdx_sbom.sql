-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE build_runs ADD COLUMN spdx_sbom_id TEXT NOT NULL DEFAULT '';
ALTER TABLE build_runs ADD COLUMN spdx_sbom_error TEXT NOT NULL DEFAULT '';
