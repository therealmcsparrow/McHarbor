-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS agent_token_verifiers (
    id                TEXT PRIMARY KEY,
    environment_id    TEXT NOT NULL UNIQUE REFERENCES environments(id) ON DELETE CASCADE,
    token_fingerprint TEXT NOT NULL,
    verifier          TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_agent_token_verifiers_verifier ON agent_token_verifiers(verifier);
