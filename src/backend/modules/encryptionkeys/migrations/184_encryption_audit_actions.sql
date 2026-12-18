-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_rotate', 'encryptionkeys', 'encryption.rotate', 'warning',
        'Data encryption key rotated; values move to the new key in the background')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_reencrypt', 'encryptionkeys', 'encryption.reencrypt', 'warning',
        'Re-encryption run started by an operator, or a run finished with its counts')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_switch', 'encryptionkeys', 'encryption.switch', 'warning',
        'Existing install switched to the encryption key ring, with or without a backup first')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_master_rewrap', 'encryptionkeys', 'encryption.master_rewrap', 'warning',
        'Key ring re-wrapped with a new master key at start-up')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_master_change', 'encryptionkeys', 'encryption.master_change', 'warning',
        'First key ring created while a previous master key was configured')
ON CONFLICT(action) DO NOTHING;
