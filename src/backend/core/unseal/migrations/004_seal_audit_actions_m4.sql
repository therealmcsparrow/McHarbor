-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_auto_unseal_refused', 'unseal', 'seal.auto_unseal_refused', 'error',
        'A node refused its auto-unseal file and stayed sealed')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_auto_unseal_created', 'unseal', 'seal.auto_unseal_created', 'warning',
        'An auto-unseal key was created')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_auto_unseal_revoked', 'unseal', 'seal.auto_unseal_revoked', 'warning',
        'An auto-unseal key was revoked')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_rekeyed', 'unseal', 'seal.rekeyed', 'warning',
        'The vault seal got a new master key and every credential was reissued')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_reshared', 'unseal', 'seal.reshared', 'warning',
        'The seal shares were reissued, or the seal moved between shares and a passphrase')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_share_accepted', 'unseal', 'seal.share_accepted', 'warning',
        'A key share was accepted toward a quorum')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_share_session_started', 'unseal', 'seal.share_session_started', 'warning',
        'An administrator asked the share holders for a quorum')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_share_session_cancelled', 'unseal', 'seal.share_session_cancelled', 'warning',
        'A request for a share quorum was cancelled')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_reset', 'unseal', 'seal.reset', 'error',
        'The vault seal was reset from the host and every sealed value was destroyed')
ON CONFLICT(action) DO NOTHING;

INSERT INTO audit_action_catalog (id, module, action, severity_default, description)
VALUES ('audit_action_seal_handover', 'unseal', 'seal.handover', 'warning',
        'An unsealed node handed the vault key to a sealed node')
ON CONFLICT(action) DO NOTHING;
