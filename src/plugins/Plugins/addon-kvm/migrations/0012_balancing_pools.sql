-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_pools (
    group_id       TEXT NOT NULL,
    environment_id TEXT NOT NULL DEFAULT '',
    pool_id        TEXT NOT NULL,
    backend        TEXT NOT NULL,
    target         TEXT NOT NULL,
    PRIMARY KEY (group_id, environment_id)
);
