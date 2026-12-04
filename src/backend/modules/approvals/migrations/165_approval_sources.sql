-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE approval_requests ADD COLUMN source_plugin TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN source_subject TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN source_key TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN source_state TEXT NOT NULL DEFAULT '';
ALTER TABLE approval_requests ADD COLUMN source_attempts INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_approval_requests_source ON approval_requests(source_plugin, source_subject, source_key);
