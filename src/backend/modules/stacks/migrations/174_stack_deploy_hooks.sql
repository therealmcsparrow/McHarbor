-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS stack_deploy_hooks (
    stack_id               TEXT PRIMARY KEY REFERENCES stacks(id) ON DELETE CASCADE,
    before_workflow_id     TEXT NOT NULL DEFAULT '',
    before_timeout_seconds INTEGER NOT NULL DEFAULT 300,
    before_on_failure      TEXT NOT NULL DEFAULT 'refuse',
    after_workflow_id      TEXT NOT NULL DEFAULT '',
    after_when             TEXT NOT NULL DEFAULT 'success',
    updated_by             TEXT NOT NULL DEFAULT '',
    updated_at             TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS stack_deploys (
    id                   TEXT PRIMARY KEY,
    stack_id             TEXT NOT NULL REFERENCES stacks(id) ON DELETE CASCADE,
    stack_name           TEXT NOT NULL,
    environment_id       TEXT NOT NULL DEFAULT '',
    action               TEXT NOT NULL,
    actor                TEXT NOT NULL DEFAULT '',
    compose_hash         TEXT NOT NULL DEFAULT '',
    status               TEXT NOT NULL,
    error_code           TEXT NOT NULL DEFAULT '',
    error_detail         TEXT NOT NULL DEFAULT '',
    origin               TEXT NOT NULL DEFAULT '',
    before_workflow_id   TEXT NOT NULL DEFAULT '',
    before_workflow_name TEXT NOT NULL DEFAULT '',
    before_run_id        TEXT NOT NULL DEFAULT '',
    before_outcome       TEXT NOT NULL DEFAULT '',
    after_workflow_id    TEXT NOT NULL DEFAULT '',
    after_workflow_name  TEXT NOT NULL DEFAULT '',
    after_run_id         TEXT NOT NULL DEFAULT '',
    started_at           TEXT NOT NULL,
    finished_at          TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_stack_deploys_stack ON stack_deploys(stack_id, started_at DESC);

UPDATE role_presets
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(role_presets.permissions)
           UNION
           SELECT value FROM json_each(json_array('stacks.hooks.manage'))
       )
   )
 WHERE EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'stacks.manage')
   AND EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'workflows.run');

UPDATE roles
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(roles.permissions)
           UNION
           SELECT value FROM json_each(json_array('stacks.hooks.manage'))
       )
   )
 WHERE json_valid(permissions)
   AND json_type(permissions) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'stacks.manage')
   AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'workflows.run');
