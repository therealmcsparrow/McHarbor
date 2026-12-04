-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS image_sboms (
    id TEXT PRIMARY KEY,
    image_digest TEXT NOT NULL,
    format TEXT NOT NULL,
    image_ref TEXT NOT NULL DEFAULT '',
    scanner TEXT NOT NULL DEFAULT '',
    environment_id TEXT,
    document BLOB NOT NULL,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    package_count INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (image_digest, format)
);

CREATE INDEX IF NOT EXISTS idx_image_sboms_environment ON image_sboms(environment_id);

CREATE TABLE IF NOT EXISTS sbom_packages (
    id TEXT PRIMARY KEY,
    sbom_id TEXT NOT NULL REFERENCES image_sboms(id) ON DELETE CASCADE,
    image_digest TEXT NOT NULL,
    name TEXT NOT NULL,
    name_lower TEXT NOT NULL,
    version TEXT NOT NULL DEFAULT '',
    purl TEXT NOT NULL DEFAULT '',
    type TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_sbom_packages_sbom ON sbom_packages(sbom_id);
CREATE INDEX IF NOT EXISTS idx_sbom_packages_name ON sbom_packages(name_lower);
CREATE INDEX IF NOT EXISTS idx_sbom_packages_digest ON sbom_packages(image_digest);
