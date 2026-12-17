-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS availability_spans (
    id TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
    subject_type TEXT NOT NULL,
    subject_id TEXT NOT NULL,
    subject_name TEXT NOT NULL DEFAULT '',
    group_key TEXT NOT NULL DEFAULT '',
    instance_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('up', 'degraded', 'down', 'unknown')),
    detail TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    ended_at TEXT,
    duration_seconds INTEGER,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_availability_spans_env_subject
    ON availability_spans(environment_id, subject_type, subject_id, started_at);

CREATE INDEX IF NOT EXISTS idx_availability_spans_ended
    ON availability_spans(ended_at);

CREATE UNIQUE INDEX IF NOT EXISTS idx_availability_spans_open
    ON availability_spans(environment_id, subject_type, subject_id) WHERE ended_at IS NULL;
