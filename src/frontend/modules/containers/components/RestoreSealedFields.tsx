// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { IconLock } from '@tabler/icons-react';
import { FormField } from '@resources/components/ui/FormField';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Switch } from '@resources/components/ui/Switch';
import type { ContainerBackupRestoreOption } from '@resources/hooks/useContainerBackups';

type RestoreSealedFieldsProps = {
  items: ContainerBackupRestoreOption[];
  passphrase: string;
  onPassphrase: (value: string) => void;
  skip: boolean;
  onSkip: (value: boolean) => void;
  disabled?: boolean;
};

/**
 * What a restore asks for when the archive holds sealed secret volumes: the backup passphrase they
 * were encrypted with (left empty, the server uses the stored one only for a caller with
 * secrets.mount.view and a live step-up window), or a choice to skip them, since the next deploy
 * recreates them from the vault.
 */
export function RestoreSealedFields({
  items,
  passphrase,
  onPassphrase,
  skip,
  onSkip,
  disabled,
}: RestoreSealedFieldsProps) {
  const { t } = useTranslation('secrets');
  const ids = useId();
  const keyId = items.find((i) => i.keyId)?.keyId;
  const anyUnstored = items.some((i) => i.keyStored === false);

  return (
    <div className="space-y-3 rounded-md border border-border p-3">
      <p className="flex items-center gap-2 text-sm font-medium text-foreground">
        <IconLock className="size-4 text-muted-foreground" aria-hidden="true" />
        {t('sealed.restore.title')}
      </p>
      <p className="text-xs text-muted-foreground">{t('sealed.restore.description')}</p>
      <FormField
        label={t('sealed.restore.passphrase')}
        description={
          anyUnstored
            ? t('sealed.restore.keyNotStored', { keyId: keyId ?? '' })
            : t('sealed.restore.keyStored', { keyId: keyId ?? '' })
        }
        htmlFor={`${ids}-passphrase`}
      >
        <PasswordInput
          id={`${ids}-passphrase`}
          value={passphrase}
          autoComplete="off"
          disabled={disabled || skip}
          onChange={(e) => onPassphrase(e.target.value)}
        />
      </FormField>
      <label htmlFor={`${ids}-skip`} className="flex items-start gap-3">
        <Switch id={`${ids}-skip`} checked={skip} disabled={disabled} onCheckedChange={onSkip} className="mt-0.5" />
        <span className="min-w-0">
          <span className="block text-sm font-medium text-foreground">{t('sealed.restore.skip')}</span>
          <span className="block text-xs text-muted-foreground">{t('sealed.restore.skipHint')}</span>
        </span>
      </label>
    </div>
  );
}
