// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { MIN_PASSPHRASE_RUNES, passphraseLength, type SealCredential, type SealMode } from '../hooks/useSeal';
import { ShareApproval } from './ShareApproval';

export type CredentialState = { useRecovery: boolean; value: string; sessionId?: string };

/** How the seal opens now, which decides the proof a change asks for. */
export type SealAccess = { mode: SealMode; need: number };

export const passphraseAccess: SealAccess = { mode: 'passphrase', need: 0 };

export const emptyCredential: CredentialState = { useRecovery: false, value: '' };

export function credentialOf(c: CredentialState): SealCredential {
  if (c.sessionId) return { sessionId: c.sessionId };
  return c.useRecovery ? { recoveryKey: c.value } : { passphrase: c.value };
}

/** Whether the proof can be sent; the server says whether a share quorum is complete. */
export function credentialReady(c: CredentialState): boolean {
  return Boolean(c.sessionId) || c.value !== '';
}

/** The proof a seal change asks for: the passphrase, the holders' shares, or the recovery key. */
export function CredentialFields({
  value,
  onChange,
  access = passphraseAccess,
}: {
  value: CredentialState;
  onChange: (next: CredentialState) => void;
  access?: SealAccess;
}) {
  const { t } = useTranslation('unseal');
  const id = useId();
  const shares = access.mode === 'shamir';
  if (shares && !value.useRecovery) {
    return (
      <div className="flex flex-col gap-1.5">
        <ShareApproval need={access.need} onSession={(sessionId) => onChange({ ...value, sessionId })} />
        <Button
          type="button"
          variant="link"
          size="sm"
          className="self-start px-0"
          onClick={() => onChange({ useRecovery: true, value: '' })}
        >
          {t('fields.useRecoveryKey')}
        </Button>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{value.useRecovery ? t('fields.recoveryKey') : t('fields.currentPassphrase')}</Label>
      {value.useRecovery ? (
        <Input
          id={id}
          autoComplete="off"
          spellCheck={false}
          value={value.value}
          onChange={(e) => onChange({ ...value, value: e.target.value })}
        />
      ) : (
        <PasswordInput
          id={id}
          autoComplete="current-password"
          value={value.value}
          onChange={(e) => onChange({ ...value, value: e.target.value })}
        />
      )}
      <Button
        type="button"
        variant="link"
        size="sm"
        className="self-start px-0"
        onClick={() => onChange({ useRecovery: !value.useRecovery, value: '' })}
      >
        {!value.useRecovery ? t('fields.useRecoveryKey') : shares ? t('fields.askHolders') : t('fields.usePassphrase')}
      </Button>
    </div>
  );
}

export type NewPassphraseState = { first: string; second: string };

export const emptyNewPassphrase: NewPassphraseState = { first: '', second: '' };

export function newPassphraseValid(p: NewPassphraseState): boolean {
  return passphraseLength(p.first) >= MIN_PASSPHRASE_RUNES && p.first === p.second;
}

/** A new passphrase typed twice, with its length against the 15-character minimum. */
export function NewPassphraseFields({
  value,
  onChange,
}: {
  value: NewPassphraseState;
  onChange: (next: NewPassphraseState) => void;
}) {
  const { t } = useTranslation('unseal');
  const firstId = useId();
  const secondId = useId();
  const chars = passphraseLength(value.first);
  const mismatch = value.second !== '' && value.first !== value.second;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={firstId}>{t('fields.newPassphrase')}</Label>
        <PasswordInput
          id={firstId}
          autoComplete="new-password"
          value={value.first}
          onChange={(e) => onChange({ ...value, first: e.target.value })}
        />
        <p className={chars >= MIN_PASSPHRASE_RUNES ? 'text-xs text-success' : 'text-xs text-muted-foreground'}>
          {t('fields.length', { chars, min: MIN_PASSPHRASE_RUNES })}
        </p>
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={secondId}>{t('fields.repeatPassphrase')}</Label>
        <PasswordInput
          id={secondId}
          autoComplete="new-password"
          value={value.second}
          onChange={(e) => onChange({ ...value, second: e.target.value })}
        />
        {mismatch && <p className="text-xs text-destructive">{t('fields.mismatch')}</p>}
      </div>
    </div>
  );
}

/** The word an operator types to confirm a seal change that cannot be undone from the UI. */
export function TypedConfirm({
  word,
  value,
  onChange,
}: {
  word: string;
  value: string;
  onChange: (v: string) => void;
}) {
  const { t } = useTranslation('unseal');
  const id = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{t('fields.typeToConfirm', { word })}</Label>
      <Input id={id} autoComplete="off" spellCheck={false} value={value} onChange={(e) => onChange(e.target.value)} />
    </div>
  );
}
