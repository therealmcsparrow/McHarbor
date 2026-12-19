-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE plugin_addon_ingress_routes ADD COLUMN prefix_key VARCHAR(191) NOT NULL DEFAULT '';
ALTER TABLE plugin_addon_ingress_routes ADD COLUMN prefix_conflict INTEGER NOT NULL DEFAULT 0;

UPDATE plugin_addon_ingress_routes
   SET prefix_key = LOWER(CASE WHEN path_prefix LIKE '%/' THEN SUBSTRING(path_prefix, 1, LENGTH(path_prefix) - 1) ELSE path_prefix END);

UPDATE plugin_addon_ingress_routes
   SET prefix_conflict = 1, prefix_key = id
 WHERE id IN (
   SELECT id FROM (
     SELECT r.id AS id FROM plugin_addon_ingress_routes r
      WHERE EXISTS (
        SELECT 1 FROM plugin_addon_ingress_routes o
         WHERE o.environment_id = r.environment_id AND o.host = r.host AND o.prefix_key = r.prefix_key AND o.id <> r.id
           AND (o.created_at < r.created_at OR (o.created_at = r.created_at AND o.id < r.id)))
   ) AS tied
 );

CREATE UNIQUE INDEX IF NOT EXISTS uq_plugin_addon_ingress_routes_prefix ON plugin_addon_ingress_routes (environment_id, host, prefix_key);
