-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_key_exposed', 'unseal', 'seal.key_exposed', 'error',
        'A node started with the vault seal on while the current master key was configured in plain form')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_unsealed_by_admin', 'unseal', 'seal.unsealed_by_admin', 'warning',
        'A signed-in administrator unsealed a node')
ON CONFLICT(action) DO NOTHING;
