-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO roles (id, name, description, permissions, is_system, created_at, updated_at)
SELECT 'role_security', 'Security', 'View settings and encryption, and rotate the encryption keys. No other admin rights.',
       '["encryption.rotate","settings.view"]', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (SELECT 1 FROM roles WHERE id = 'role_security' OR name = 'Security');
