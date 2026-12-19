-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_kubernetes_argocd (
    cluster_id       TEXT PRIMARY KEY,
    server_url       TEXT NOT NULL DEFAULT '',
    api_token        TEXT NOT NULL DEFAULT '',
    ca_cert          TEXT NOT NULL DEFAULT '',
    default_sync_via TEXT NOT NULL DEFAULT 'kubernetes',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
