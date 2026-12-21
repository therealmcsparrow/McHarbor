-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE sealed_storage_envs ADD COLUMN verification VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE sealed_storage_envs ADD COLUMN verification_by VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE sealed_storage_envs ADD COLUMN verification_root TEXT NOT NULL DEFAULT '';
ALTER TABLE sealed_storage_envs ADD COLUMN verification_at TEXT NOT NULL DEFAULT '';
ALTER TABLE sealed_storage_envs ADD COLUMN verification_checks TEXT NOT NULL DEFAULT '';
