-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE plugin_addon_ingress_routes ADD COLUMN sleep_project TEXT NOT NULL DEFAULT '';
ALTER TABLE plugin_addon_ingress_routes ADD COLUMN wake_url TEXT NOT NULL DEFAULT '';
ALTER TABLE plugin_addon_ingress_routes ADD COLUMN wake_token TEXT NOT NULL DEFAULT '';
