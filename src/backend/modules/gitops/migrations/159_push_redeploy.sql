-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE gitops_stack_sources ADD COLUMN redeploy_on_push INTEGER NOT NULL DEFAULT 0;
ALTER TABLE gitops_stack_sources ADD COLUMN watch_paths TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS gitops_push_deliveries (
    id            TEXT PRIMARY KEY,
    repo_id       TEXT NOT NULL,
    delivery_id   TEXT NOT NULL,
    forge         TEXT NOT NULL DEFAULT '',
    ref           TEXT NOT NULL DEFAULT '',
    branch        TEXT NOT NULL DEFAULT '',
    before_sha    TEXT NOT NULL DEFAULT '',
    after_sha     TEXT NOT NULL DEFAULT '',
    mode          TEXT NOT NULL DEFAULT '',
    changed_count INTEGER NOT NULL DEFAULT 0,
    status        TEXT NOT NULL DEFAULT 'accepted',
    note          TEXT NOT NULL DEFAULT '',
    received_at   TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at    TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_gitops_push_deliveries_replay ON gitops_push_deliveries(repo_id, delivery_id);
CREATE INDEX IF NOT EXISTS idx_gitops_push_deliveries_received ON gitops_push_deliveries(repo_id, received_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_gitops_push_deliveries_content ON gitops_push_deliveries(repo_id, ref, after_sha) WHERE status <> 'ignored' AND status <> 'failed';

CREATE TABLE IF NOT EXISTS gitops_push_results (
    id             TEXT PRIMARY KEY,
    delivery_id    TEXT NOT NULL,
    stack_id       TEXT NOT NULL,
    stack_name     TEXT NOT NULL,
    environment_id TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'queued',
    actor          TEXT NOT NULL DEFAULT '',
    message        TEXT NOT NULL DEFAULT '',
    started_at     TEXT NOT NULL DEFAULT '',
    finished_at    TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at     TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE INDEX IF NOT EXISTS idx_gitops_push_results_delivery ON gitops_push_results(delivery_id);
CREATE INDEX IF NOT EXISTS idx_gitops_push_results_stack ON gitops_push_results(stack_id);
