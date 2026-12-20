-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS secret_move_reviews (
    secret_id        TEXT PRIMARY KEY REFERENCES secrets(id) ON DELETE CASCADE,
    from_folder      TEXT NOT NULL DEFAULT '',
    to_folder        TEXT NOT NULL DEFAULT '',
    reference_count  INTEGER NOT NULL DEFAULT 0,
    moved_by         TEXT NOT NULL DEFAULT '',
    moved_at         TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
