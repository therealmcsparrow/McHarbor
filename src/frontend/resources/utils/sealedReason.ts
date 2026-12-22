// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** The i18n key (secrets namespace) for a sealed-volume refusal code the backup options carry; unknown codes read generically. */
export function sealedReasonKey(code: string | undefined) {
  switch (code) {
    case 'err.sealed.backup_key_missing':
      return 'sealed.reason.backupKeyMissing' as const;
    case 'err.seal.vault_sealed':
      return 'sealed.reason.vaultSealed' as const;
    case 'err.sealed.root_missing':
      return 'sealed.reason.rootMissing' as const;
    case 'err.sealed.not_readable':
      return 'sealed.reason.notReadable' as const;
    default:
      return 'sealed.reason.other' as const;
  }
}
