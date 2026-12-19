-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_kubernetes_policy_assignments (
    id         TEXT PRIMARY KEY,
    cluster_id TEXT NOT NULL,
    namespace  TEXT NOT NULL,
    kind       TEXT NOT NULL,
    pack       TEXT NOT NULL,
    state      TEXT NOT NULL DEFAULT 'applied',
    spec       TEXT NOT NULL DEFAULT '{}',
    previous   TEXT NOT NULL DEFAULT '{}',
    applied_by TEXT NOT NULL DEFAULT '',
    applied_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (cluster_id, namespace, kind)
);
