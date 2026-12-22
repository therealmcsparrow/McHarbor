-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS api_key_trust_policies (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    issuer_preset TEXT NOT NULL DEFAULT 'custom',
    issuer TEXT NOT NULL,
    audience TEXT NOT NULL DEFAULT 'mcharbor',
    claim_rules TEXT NOT NULL DEFAULT '[]',
    role_ids TEXT NOT NULL DEFAULT '[]',
    scopes TEXT NOT NULL DEFAULT '[]',
    environment_ids TEXT NOT NULL DEFAULT '[]',
    ttl_minutes INTEGER NOT NULL DEFAULT 15,
    max_token_age_minutes INTEGER NOT NULL DEFAULT 60,
    enabled INTEGER NOT NULL DEFAULT 1,
    revision INTEGER NOT NULL DEFAULT 1,
    principal_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_by TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT '',
    last_exchange_at TEXT,
    created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE INDEX IF NOT EXISTS idx_api_key_trust_policies_principal ON api_key_trust_policies(principal_id);
CREATE INDEX IF NOT EXISTS idx_api_key_trust_policies_issuer ON api_key_trust_policies(issuer);

CREATE TABLE IF NOT EXISTS api_key_workload_jtis (
    id TEXT PRIMARY KEY,
    policy_id TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE INDEX IF NOT EXISTS idx_api_key_workload_jtis_expiry ON api_key_workload_jtis(expires_at);

ALTER TABLE api_keys ADD COLUMN workload_policy_id TEXT;
CREATE INDEX IF NOT EXISTS idx_api_keys_workload_policy ON api_keys(workload_policy_id);
ALTER TABLE api_keys ADD COLUMN on_behalf_grant_id TEXT;
ALTER TABLE api_keys ADD COLUMN minted_by TEXT;

CREATE TABLE IF NOT EXISTS api_key_on_behalf_principals (
    id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    grant_id TEXT NOT NULL DEFAULT '',
    enabled_by TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
    updated_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
