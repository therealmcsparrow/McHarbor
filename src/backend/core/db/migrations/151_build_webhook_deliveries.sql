-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS build_webhook_deliveries (
    definition_id TEXT NOT NULL REFERENCES build_definitions(id) ON DELETE CASCADE,
    delivery_id   TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    PRIMARY KEY (definition_id, delivery_id)
);

CREATE INDEX IF NOT EXISTS idx_build_webhook_deliveries_created ON build_webhook_deliveries(created_at);
