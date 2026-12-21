-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

UPDATE role_presets
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(role_presets.permissions)
           UNION
           SELECT value FROM json_each(json_array('alerts.acknowledge'))
       )
   )
 WHERE json_valid(permissions)
   AND json_type(permissions) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'alerts.manage')
   AND NOT EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'alerts.acknowledge');

UPDATE roles
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(roles.permissions)
           UNION
           SELECT value FROM json_each(json_array('alerts.acknowledge'))
       )
   )
 WHERE json_valid(permissions)
   AND json_type(permissions) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'alerts.manage')
   AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'alerts.acknowledge');

UPDATE api_keys
   SET scopes = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(api_keys.scopes)
           UNION
           SELECT value FROM json_each(json_array('alerts.acknowledge'))
       )
   )
 WHERE json_valid(scopes)
   AND json_type(scopes) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(api_keys.scopes) WHERE value = 'alerts.manage')
   AND NOT EXISTS (SELECT 1 FROM json_each(api_keys.scopes) WHERE value = 'alerts.acknowledge');
