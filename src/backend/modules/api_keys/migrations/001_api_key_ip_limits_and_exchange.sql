-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE api_keys ADD COLUMN allowed_cidrs TEXT NOT NULL DEFAULT '[]';
ALTER TABLE api_keys ADD COLUMN parent_id TEXT;
ALTER TABLE api_keys ADD COLUMN ephemeral INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_api_keys_parent ON api_keys(parent_id);
CREATE INDEX IF NOT EXISTS idx_api_keys_ephemeral_expiry ON api_keys(ephemeral, expires_at);
