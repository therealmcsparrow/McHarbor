-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS auth_sign_in_markers (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO auth_sign_in_markers (id, user_id, created_at, updated_at)
SELECT 'seed-' || id, id, last_login, last_login FROM users WHERE last_login IS NOT NULL AND last_login <> '';
