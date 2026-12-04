-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS stack_git_backup_plans (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    repo_id       TEXT NOT NULL,
    branch        TEXT NOT NULL DEFAULT 'main',
    path_prefix   TEXT NOT NULL DEFAULT '',
    cron          TEXT NOT NULL DEFAULT '',
    enabled       INTEGER NOT NULL DEFAULT 1,
    next_run_at   TEXT,
    last_run_at   TEXT,
    last_status   TEXT NOT NULL DEFAULT '',
    last_commit   TEXT NOT NULL DEFAULT '',
    last_error    TEXT NOT NULL DEFAULT '',
    created_by    TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at    TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE INDEX IF NOT EXISTS idx_stack_git_backup_plans_repo ON stack_git_backup_plans(repo_id);
CREATE INDEX IF NOT EXISTS idx_stack_git_backup_plans_due ON stack_git_backup_plans(enabled, next_run_at);

CREATE TABLE IF NOT EXISTS stack_git_backup_runs (
    id            TEXT PRIMARY KEY,
    plan_id       TEXT NOT NULL,
    trigger_kind  TEXT NOT NULL DEFAULT 'manual',
    status        TEXT NOT NULL,
    commit_sha    TEXT NOT NULL DEFAULT '',
    changed       INTEGER NOT NULL DEFAULT 0,
    stack_count   INTEGER NOT NULL DEFAULT 0,
    error         TEXT NOT NULL DEFAULT '',
    started_at    TEXT NOT NULL,
    completed_at  TEXT
);
CREATE INDEX IF NOT EXISTS idx_stack_git_backup_runs_plan ON stack_git_backup_runs(plan_id, started_at);
