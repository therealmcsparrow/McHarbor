-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS sealed_rematerialise (
    env_id      VARCHAR(64) NOT NULL,
    volume_name VARCHAR(255) NOT NULL,
    mode        VARCHAR(16) NOT NULL,
    marked_at   TEXT NOT NULL,
    PRIMARY KEY (env_id, volume_name)
);
