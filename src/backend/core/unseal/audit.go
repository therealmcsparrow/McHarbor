// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

// Audit actions of the vault seal. Details never carry a passphrase, a share, a key or file content.
const (
	// ActionEnabled is the seal turned on (warning).
	ActionEnabled = "seal.enabled"
	// ActionDisabled is the seal turned off (warning).
	ActionDisabled = "seal.disabled"
	// ActionUnsealed is a node unsealed, with the method (warning).
	ActionUnsealed = "seal.unsealed"
	// ActionUnsealFailed is a credential that did not open the seal, with the method and IP (warning).
	ActionUnsealFailed = "seal.unseal_failed"
	// ActionSealed is a node sealed by an operator or at start-up (warning).
	ActionSealed = "seal.sealed"
	// ActionPassphraseChanged is a new passphrase envelope (warning).
	ActionPassphraseChanged = "seal.passphrase_changed"
	// ActionSettingsChanged is a change of peer_handover or reset_without_passphrase (warning).
	ActionSettingsChanged = "seal.settings_changed"
	// ActionLocked is the lockout starting after repeated failures (error).
	ActionLocked = "seal.locked"
	// ActionCredentialsReset is credentials reissued without the old passphrase (error).
	ActionCredentialsReset = "seal.credentials_reset"
	// ActionKeyExposed is a node started with the seal on while the current master was configured in plain form (error).
	ActionKeyExposed = "seal.key_exposed"
	// ActionUnsealedByAdmin is a signed-in administrator's unseal, which the anonymous lockout does not block (warning).
	ActionUnsealedByAdmin = "seal.unsealed_by_admin"
	// ActionAutoUnsealRefused is a node whose auto-unseal file did not pass its checks (error).
	ActionAutoUnsealRefused = "seal.auto_unseal_refused"
	// ActionAutoUnsealCreated is a new auto-unseal key, whose file content was shown once (warning).
	ActionAutoUnsealCreated = "seal.auto_unseal_created"
	// ActionAutoUnsealRevoked is an auto-unseal key deleted (warning).
	ActionAutoUnsealRevoked = "seal.auto_unseal_revoked"
	// ActionHandover is this node passing the key, encrypted, to a sealed node (warning).
	ActionHandover = "seal.handover"
	// ActionReset is the local seal-reset command: every sealed value destroyed (error).
	ActionReset = "seal.reset"
	// ActionRekeyed is a new master with every credential reissued (warning).
	ActionRekeyed = "seal.rekeyed"
	// ActionReshared is a new set of shares, or a switch between shares and a passphrase (warning).
	ActionReshared = "seal.reshared"
	// ActionShareAccepted is one share accepted toward a quorum, with its number (warning).
	ActionShareAccepted = "seal.share_accepted"
	// ActionSessionStarted is an administrator asking the holders for a quorum (warning).
	ActionSessionStarted = "seal.share_session_started"
	// ActionSessionCancelled is that request withdrawn (warning).
	ActionSessionCancelled = "seal.share_session_cancelled"
)
