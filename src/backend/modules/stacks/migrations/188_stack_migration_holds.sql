-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS stack_migration_holds (
    stack_id   TEXT PRIMARY KEY,
    stack_name TEXT NOT NULL,
    holder     TEXT NOT NULL,
    held_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS stack_rehomed_from (
    stack_id    TEXT NOT NULL,
    environment TEXT NOT NULL,
    rehomed_at  TEXT NOT NULL,
    PRIMARY KEY (stack_id, environment)
);
