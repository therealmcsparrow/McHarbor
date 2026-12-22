// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconKey } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { FormField } from '@resources/components/ui/FormField';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useBackupKeyStatus, useSetBackupKey } from '@resources/hooks/useSealedSecrets';
import { useStepUp } from '@resources/hooks/useSecrets';
import { formatDate } from '@resources/utils/format';

/** Must equal backupPassphraseMinRunes in modules/secrets/sealed_handler.go. */
const PASSPHRASE_MIN_LENGTH = 12;

/**
 * The passphrase sealed volumes are encrypted with inside container backups. The panel shows the
 * active key's id, who set it and when, never the passphrase; setting a new one needs a step-up and
 * keeps the older keys, so earlier backups still restore.
 */
export function BackupKeyPanel() {
  const { t } = useTranslation('secrets');
  const gate = usePermissionGate(PERM.SECRETS_BACKUP_KEY_MANAGE);
  const keyStatus = useBackupKeyStatus(gate.allowed);
  const setKey = useSetBackupKey();
  const stepUp = useStepUp();
  const [asking, setAsking] = useState(false);
  const [passphrase, setPassphrase] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const dismiss = () => {
    setAsking(false);
    setPassphrase('');
    setConfirmation('');
    setPassword('');
    setTotpCode('');
    stepUp.reset();
    setKey.reset();
  };

  const valid = passphrase.length >= PASSPHRASE_MIN_LENGTH && passphrase === confirmation;
  const mismatch = confirmation !== '' && passphrase !== confirmation;

  const save = () => {
    if (!valid || stepUp.isPending || setKey.isPending) return;
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      { onSuccess: () => setKey.mutate({ passphrase }, { onSuccess: dismiss }) },
    );
  };

  let body;
  if (gate.denied) {
    body = <p className="text-xs text-muted-foreground">{gate.reason}</p>;
  } else if (keyStatus.isPending) {
    body = <Spinner />;
  } else if (keyStatus.isError) {
    body = <ErrorState error={keyStatus.error} onRetry={() => void keyStatus.refetch()} />;
  } else if (!keyStatus.data.configured) {
    body = <p className="text-sm text-muted-foreground">{t('sealed.backupKey.none')}</p>;
  } else {
    const k = keyStatus.data;
    body = (
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
        <dt className="text-muted-foreground">{t('sealed.backupKey.keyId')}</dt>
        <dd className="font-mono">{k.keyId}</dd>
        <dt className="text-muted-foreground">{t('sealed.backupKey.setBy')}</dt>
        <dd>{k.setBy}</dd>
        <dt className="text-muted-foreground">{t('sealed.backupKey.setAt')}</dt>
        <dd>{k.setAt ? formatDate(k.setAt) : ''}</dd>
        <dt className="text-muted-foreground">{t('sealed.backupKey.previous')}</dt>
        <dd>{k.previousKeys}</dd>
      </dl>
    );
  }

  const failure = stepUp.error ?? setKey.error;

  return (
    <section className="space-y-3 rounded-lg border border-border bg-card p-4">
      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1">
          <h3 className="flex items-center gap-2 text-sm font-medium text-foreground">
            <IconKey className="size-4 text-muted-foreground" aria-hidden="true" />
            {t('sealed.backupKey.title')}
          </h3>
          <p className="text-xs text-muted-foreground">{t('sealed.backupKey.description')}</p>
        </div>
        <Button size="sm" variant="outline" permission={PERM.SECRETS_BACKUP_KEY_MANAGE} onClick={() => setAsking(true)}>
          {t('sealed.backupKey.set')}
        </Button>
      </div>
      {body}

      <Dialog open={asking} onOpenChange={(next) => !next && dismiss()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('sealed.backupKey.dialogTitle')}</DialogTitle>
            <DialogDescription>{t('sealed.backupKey.dialogDescription')}</DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <FormField
              label={t('sealed.backupKey.passphrase')}
              description={t('sealed.backupKey.minLength', { min: PASSPHRASE_MIN_LENGTH })}
              htmlFor="sealed-backup-passphrase"
            >
              <PasswordInput
                id="sealed-backup-passphrase"
                value={passphrase}
                autoComplete="new-password"
                onChange={(e) => setPassphrase(e.target.value)}
              />
            </FormField>
            <FormField label={t('sealed.backupKey.confirm')} htmlFor="sealed-backup-confirm">
              <PasswordInput
                id="sealed-backup-confirm"
                value={confirmation}
                autoComplete="new-password"
                onChange={(e) => setConfirmation(e.target.value)}
              />
            </FormField>
            {mismatch && (
              <p role="alert" className="text-xs text-destructive">
                {t('sealed.backupKey.mismatch')}
              </p>
            )}
            <StepUpFields password={password} totpCode={totpCode} onPassword={setPassword} onTotpCode={setTotpCode} />
            {failure && (
              <p role="alert" className="text-xs break-words text-destructive">
                {failure.message}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={dismiss}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              permission={PERM.SECRETS_BACKUP_KEY_MANAGE}
              disabled={!valid || (password === '' && totpCode === '') || stepUp.isPending || setKey.isPending}
              onClick={save}
            >
              {t('sealed.backupKey.save')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
