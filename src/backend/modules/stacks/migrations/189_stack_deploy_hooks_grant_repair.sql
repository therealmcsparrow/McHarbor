-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

UPDATE role_presets
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(role_presets.permissions)
           UNION
           SELECT value FROM json_each(json_array('stacks.hooks.manage'))
       )
   )
 WHERE json_valid(permissions)
   AND json_type(permissions) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'stacks.manage')
   AND EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'workflows.run')
   AND NOT EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'stacks.hooks.manage');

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
   AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'workflows.run')
   AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'stacks.hooks.manage');
