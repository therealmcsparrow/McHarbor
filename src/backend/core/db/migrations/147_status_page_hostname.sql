-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE status_pages ADD COLUMN custom_hostname TEXT NOT NULL DEFAULT '';
ALTER TABLE status_pages ADD COLUMN hostname_plugin TEXT NOT NULL DEFAULT '';
ALTER TABLE status_pages ADD COLUMN hostname_environment TEXT NOT NULL DEFAULT '';
ALTER TABLE status_pages ADD COLUMN hostname_status TEXT NOT NULL DEFAULT '';
ALTER TABLE status_pages ADD COLUMN hostname_detail TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_status_pages_hostname ON status_pages(custom_hostname) WHERE custom_hostname <> '';
