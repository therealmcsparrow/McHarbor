-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE stack_git_backup_plans ADD COLUMN environment_id TEXT NOT NULL DEFAULT '';
ALTER TABLE stack_git_backup_plans ADD COLUMN scope_owner TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_stack_git_backup_plans_environment ON stack_git_backup_plans(environment_id);
