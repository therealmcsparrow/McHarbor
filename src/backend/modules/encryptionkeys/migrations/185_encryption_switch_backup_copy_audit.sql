-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_encryption_switch_backup_copy', 'encryptionkeys', 'encryption.switch_backup_copy', 'info',
        'Pre-switch instance backup copied to the storage locations of an instance-backup schedule, per location')
ON CONFLICT(action) DO NOTHING;
