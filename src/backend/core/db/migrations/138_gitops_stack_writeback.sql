-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS gitops_stack_sources (
    id                     TEXT PRIMARY KEY,
    stack_id               TEXT NOT NULL,
    repo_id                TEXT NOT NULL,
    branch                 TEXT NOT NULL DEFAULT 'main',
    compose_path           TEXT NOT NULL DEFAULT 'docker-compose.yml',
    env_path               TEXT NOT NULL DEFAULT '',
    git_writeback          TEXT NOT NULL DEFAULT 'off',
    last_commit            TEXT NOT NULL DEFAULT '',
    last_writeback_at      TEXT,
    last_writeback_commit  TEXT NOT NULL DEFAULT '',
    last_writeback_branch  TEXT NOT NULL DEFAULT '',
    last_pull_request_url  TEXT NOT NULL DEFAULT '',
    updated_by             TEXT NOT NULL DEFAULT '',
    created_at             TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at             TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_gitops_stack_sources_stack ON gitops_stack_sources(stack_id);
CREATE INDEX IF NOT EXISTS idx_gitops_stack_sources_repo ON gitops_stack_sources(repo_id);
