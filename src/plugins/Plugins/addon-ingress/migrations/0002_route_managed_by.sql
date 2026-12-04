-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE plugin_addon_ingress_routes ADD COLUMN managed_by TEXT NOT NULL DEFAULT '';
