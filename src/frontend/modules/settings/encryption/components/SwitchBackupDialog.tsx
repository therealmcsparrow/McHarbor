// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { needsPassphrase, useSwitchKeyRing } from '../hooks/useEncryption';

/** The backend refuses a shorter backup passphrase with err.encryption.backup_passphrase_invalid. */
const MIN_PASSPHRASE = 12;

type SwitchBackupDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function SwitchBackupDialog({ open: isOpen, onOpenChange, onSuccess }: SwitchBackupDialogProps) {
  const { t } = useTranslation('encryption');
  const { mutate, reset, isPending, isError, error } = useSwitchKeyRing();
  const [passphrase, setPassphrase] = useState('');
  const [repeat, setRepeat] = useState('');
  const [askForPassphrase, setAskForPassphrase] = useState(false);

  const mismatch = repeat !== '' && passphrase !== repeat;
  const unusable = askForPassphrase && (Array.from(passphrase).length < MIN_PASSPHRASE || passphrase !== repeat);

  // The passphrase is cleared on every close so it never outlives the dialog in component state.
  function finish() {
    reset();
    setPassphrase('');
    setRepeat('');
    setAskForPassphrase(false);
    onOpenChange(false);
  }

  function submit() {
    mutate(askForPassphrase ? { withBackup: true, passphrase } : { withBackup: true }, {
      onSuccess: () => {
        finish();
        onSuccess?.();
      },
      onError: (failure) => {
        if (needsPassphrase(failure)) setAskForPassphrase(true);
      },
    });
  }

  return (
    <ConfirmDialog
      open={isOpen}
      onOpenChange={(next) => (next ? onOpenChange(true) : finish())}
      title={t('switch.backupTitle')}
      description={t('switch.backupDescription')}
      confirmLabel={t('switch.backupConfirm')}
      variant="caution"
      loading={isPending}
      disabled={unusable}
      permission={PERM.ENCRYPTION_ROTATE}
      onConfirm={submit}
    >
      {askForPassphrase && (
        <div className="space-y-3">
          <p className="text-sm text-muted-foreground">{t('switch.passphraseNeeded')}</p>
          <div className="space-y-1.5">
            <Label htmlFor="encryption-switch-passphrase">{t('switch.passphrase')}</Label>
            <PasswordInput
              id="encryption-switch-passphrase"
              autoComplete="new-password"
              value={passphrase}
              onChange={(change) => setPassphrase(change.target.value)}
            />
            <p className="text-xs text-muted-foreground">{t('switch.passphraseHint', { min: MIN_PASSPHRASE })}</p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="encryption-switch-passphrase-repeat">{t('switch.passphraseConfirm')}</Label>
            <PasswordInput
              id="encryption-switch-passphrase-repeat"
              autoComplete="new-password"
              value={repeat}
              aria-invalid={mismatch}
              onChange={(change) => setRepeat(change.target.value)}
            />
            {mismatch && (
              <p role="alert" className="text-xs text-destructive">
                {t('switch.passphraseMismatch')}
              </p>
            )}
          </div>
        </div>
      )}
      {isError && !needsPassphrase(error) && (
        <p
          role="alert"
          className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
        >
          {error.message}
        </p>
      )}
    </ConfirmDialog>
  );
}
