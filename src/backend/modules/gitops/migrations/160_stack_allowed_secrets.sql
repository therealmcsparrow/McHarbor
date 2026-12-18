-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE gitops_stack_sources ADD COLUMN allowed_secrets TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_stack_sources ADD COLUMN allowed_secrets_seed INTEGER NOT NULL DEFAULT 0;
UPDATE gitops_stack_sources SET allowed_secrets_seed = 1;
