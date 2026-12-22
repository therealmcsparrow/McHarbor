-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_enabled', 'unseal', 'seal.enabled', 'warning',
        'Vault seal turned on: the master key now exists only inside envelopes')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_disabled', 'unseal', 'seal.disabled', 'warning',
        'Vault seal turned off: the master key is stored in the data directory again')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_unsealed', 'unseal', 'seal.unsealed', 'warning',
        'A node was unsealed with a passphrase or recovery key')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_unseal_failed', 'unseal', 'seal.unseal_failed', 'warning',
        'A passphrase or recovery key did not open the seal')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_sealed', 'unseal', 'seal.sealed', 'warning',
        'A node was sealed by an operator or started sealed')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_passphrase_changed', 'unseal', 'seal.passphrase_changed', 'warning',
        'The seal passphrase was changed')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_settings_changed', 'unseal', 'seal.settings_changed', 'warning',
        'A vault seal setting was changed')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_locked', 'unseal', 'seal.locked', 'error',
        'Repeated failed unseal attempts started a lockout')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_credentials_reset', 'unseal', 'seal.credentials_reset', 'error',
        'Seal credentials were reissued without the old passphrase')
ON CONFLICT(action) DO NOTHING;
