-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

-- Roles created from a template before approvals.run joined it still hold account.self.manage
-- without the key. Grant it to every such role. Safe to replay: the key is merged, never repeated.
-- The guard is a text match, not a correlated json_each, because MySQL cannot express a correlated one.
UPDATE roles
   SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(roles.permissions)
           UNION
           SELECT value FROM json_each(json_array('approvals.run'))
       )
   )
 WHERE json_valid(permissions)
   AND permissions LIKE '%"account.self.manage"%';
