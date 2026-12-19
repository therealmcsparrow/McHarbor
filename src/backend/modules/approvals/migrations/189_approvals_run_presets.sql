-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

-- Every built-in role template that lets a user manage their own account also lets that user run
-- their own approved requests with an API key. Safe to replay: the key is merged, never repeated.
UPDATE role_presets
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(role_presets.permissions)
           UNION
           SELECT value FROM json_each(json_array('approvals.run'))
       )
   )
 WHERE json_valid(permissions)
   AND json_type(permissions) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'account.self.manage');
