-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO permission_catalog (key, category, action, description, scope, is_system, is_elevatable)
VALUES ('alerts.acknowledge', 'alerts', 'acknowledge', 'Acknowledge a firing alert', 'global', 1, 0)
ON CONFLICT (key) DO NOTHING;

UPDATE role_presets
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(role_presets.permissions)
           UNION
           SELECT value FROM json_each(json_array('alerts.acknowledge'))
       )
   )
 WHERE EXISTS (SELECT 1 FROM json_each(role_presets.permissions) WHERE value = 'alerts.manage');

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
   AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'alerts.manage');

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
   AND EXISTS (SELECT 1 FROM json_each(api_keys.scopes) WHERE value = 'alerts.manage');

INSERT OR IGNORE INTO user_permissions
       (id, user_id, permission_key, effect, environment_id, stack_name, resource_type, resource_id,
        granted_by, expires_at, reason, created_at, updated_at)
SELECT id || ':ack', user_id, 'alerts.acknowledge', effect, environment_id, stack_name, resource_type, resource_id,
       granted_by, expires_at, reason, created_at, updated_at
  FROM user_permissions
 WHERE permission_key = 'alerts.manage';

INSERT OR IGNORE INTO rbac_policy_bindings (id, policy_id, permission_key)
SELECT id || ':ack', policy_id, 'alerts.acknowledge'
  FROM rbac_policy_bindings
 WHERE permission_key = 'alerts.manage';
