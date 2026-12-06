-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS plugin_addon_podman_kube_specs (
    environment_id  TEXT NOT NULL,
    pod_name        TEXT NOT NULL,
    pod_id          TEXT NOT NULL,
    yaml_enc        TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    PRIMARY KEY (environment_id, pod_name)
);
