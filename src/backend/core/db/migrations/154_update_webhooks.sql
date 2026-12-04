-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS update_webhooks (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL,
    kind                 TEXT NOT NULL,
    secret               TEXT NOT NULL,
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL,
    last_delivery_at     TEXT NOT NULL DEFAULT '',
    last_delivery_status TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS update_webhook_deliveries (
    webhook_id  TEXT NOT NULL REFERENCES update_webhooks(id) ON DELETE CASCADE,
    delivery_id TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (webhook_id, delivery_id)
);

CREATE INDEX IF NOT EXISTS idx_update_webhook_deliveries_created ON update_webhook_deliveries(created_at);
