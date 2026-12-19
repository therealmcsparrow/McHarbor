// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useVaultSecrets } from '../hooks/useLoki';
import { VAULT_PERM } from '../permissions';

type Props = { value: string; onChange: (name: string) => void };

/** Names only: the value stays in the vault until the server reads it as the connecting user. */
export function VaultSecretField({ value, onChange }: Props) {
  const { t } = useTranslation('loki');
  const canView = usePermissionGate(VAULT_PERM.VIEW).allowed;
  const canReveal = usePermissionGate(VAULT_PERM.REVEAL).allowed;
  const listable = canView && canReveal;
  const [typed, setTyped] = useState(false);
  const { data: names = [] } = useVaultSecrets(listable && !typed);
  return (
    <div className="grid gap-1.5">
      <Label htmlFor="loki-auth-secret">{t('setup.authSecret')}</Label>
      {typed || !listable ? (
        <Input id="loki-auth-secret" value={value} autoComplete="off" onChange={(e) => onChange(e.target.value)} />
      ) : (
        <Select
          value={value}
          onChange={onChange}
          ariaLabel={t('setup.authSecret')}
          placeholder={t('setup.secretPlaceholder')}
          options={names.map((s) => ({ value: s.name, label: s.name }))}
        />
      )}
      {listable ? (
        <Button type="button" variant="link" size="sm" className="justify-self-start px-0" onClick={() => setTyped((v) => !v)}>
          {t('setup.enterManually')}
        </Button>
      ) : (
        <p className="text-xs text-muted-foreground">{t('setup.noSecretAccess')}</p>
      )}
    </div>
  );
}
