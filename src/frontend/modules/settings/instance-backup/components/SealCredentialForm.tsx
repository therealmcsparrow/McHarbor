// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Select } from '@resources/components/ui/Select';
import { Textarea } from '@resources/components/ui/Textarea';
import { PERM } from '@core/auth/permissionKeys';
import type { SealCredential } from '../hooks/useInstanceRestore';

type Kind = 'passphrase' | 'recoveryKey' | 'shares';

type SealCredentialFormProps = {
  busy: boolean;
  onSubmit: (credential: SealCredential) => void;
};

/** Asks for a credential of the vault seal a sealed export was made under, which its single categories need. */
export function SealCredentialForm({ busy, onSubmit }: SealCredentialFormProps) {
  const { t } = useTranslation('instancebackup');
  const [kind, setKind] = useState<Kind>('passphrase');
  const [value, setValue] = useState('');

  const submit = () => {
    if (kind === 'shares') onSubmit({ shares: value.split(/\s+/).filter(Boolean) });
    else onSubmit({ [kind]: kind === 'recoveryKey' ? value.trim() : value });
  };

  return (
    <form
      className="flex flex-col gap-3 rounded-md border border-border p-4"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <p className="text-sm text-muted-foreground">{t('restore.seal.help')}</p>
      <div className="flex flex-col gap-1.5">
        <Label>{t('restore.seal.kind')}</Label>
        <Select
          value={kind}
          onChange={(next) => {
            setKind(next as Kind);
            setValue('');
          }}
          ariaLabel={t('restore.seal.kind')}
          options={(['passphrase', 'recoveryKey', 'shares'] as const).map((k) => ({
            value: k,
            label: t(`restore.seal.kinds.${k}`),
          }))}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="ib-seal-credential">{t(`restore.seal.kinds.${kind}`)}</Label>
        {kind === 'shares' ? (
          <Textarea
            id="ib-seal-credential"
            autoComplete="off"
            spellCheck={false}
            rows={4}
            placeholder={t('restore.seal.sharesPlaceholder')}
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        ) : (
          <PasswordInput
            id="ib-seal-credential"
            autoComplete="off"
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        )}
      </div>
      <Button
        type="submit"
        className="self-end"
        permission={PERM.INSTANCE_BACKUP_RESTORE}
        disabled={busy || value.trim() === ''}
      >
        {t('restore.seal.submit')}
      </Button>
    </form>
  );
}
