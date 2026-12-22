-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE api_keys ADD COLUMN require_signed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE api_keys ADD COLUMN signing_secret TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS api_key_signature_nonces (
    id TEXT PRIMARY KEY,
    api_key_id TEXT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    nonce_hash TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_key_signature_nonces_key_nonce
    ON api_key_signature_nonces(api_key_id, nonce_hash);

CREATE INDEX IF NOT EXISTS idx_api_key_signature_nonces_expires
    ON api_key_signature_nonces(expires_at);

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_api_key_signature_refused', 'api_keys', 'api_key.signature_refused', 'warning',
        'Request with an API key that requires signed requests was refused: missing, stale, replayed or wrong signature')
ON CONFLICT(action) DO NOTHING;
