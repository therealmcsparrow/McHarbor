-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS autoscale_policies (
    id                          TEXT PRIMARY KEY,
    stack_name                  TEXT NOT NULL,
    service                     TEXT NOT NULL,
    environment_id              TEXT NOT NULL DEFAULT '',
    enabled                     INTEGER NOT NULL DEFAULT 0,
    min_replicas                INTEGER NOT NULL DEFAULT 1,
    max_replicas                INTEGER NOT NULL DEFAULT 1,
    cpu_target                  REAL NOT NULL DEFAULT 0,
    memory_target               REAL NOT NULL DEFAULT 0,
    rps_target                  REAL NOT NULL DEFAULT 0,
    scale_up_cooldown_seconds   INTEGER NOT NULL DEFAULT 60,
    scale_down_cooldown_seconds INTEGER NOT NULL DEFAULT 300,
    updated_by                  TEXT NOT NULL DEFAULT '',
    last_scaled_at              TEXT NOT NULL DEFAULT '',
    last_decision               TEXT NOT NULL DEFAULT '',
    ingress_error               TEXT NOT NULL DEFAULT '',
    ingress_notice              TEXT NOT NULL DEFAULT '',
    created_at                  TEXT NOT NULL,
    updated_at                  TEXT NOT NULL,
    UNIQUE (stack_name, service)
);

CREATE INDEX IF NOT EXISTS idx_autoscale_policies_enabled ON autoscale_policies(enabled);
