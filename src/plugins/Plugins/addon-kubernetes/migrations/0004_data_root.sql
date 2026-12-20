-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_kubernetes_data_roots (
    cluster_id   TEXT PRIMARY KEY,
    root         TEXT NOT NULL,
    node         TEXT NOT NULL,
    hostname     TEXT NOT NULL,
    validated_at TEXT NOT NULL,
    validated_by TEXT NOT NULL DEFAULT ''
);
