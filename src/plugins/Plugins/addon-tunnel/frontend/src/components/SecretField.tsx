// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useVaultSecrets } from '../hooks/useTunnels';
import { SECRETS_PERM } from '../permissions';

type Props = {
  id: string;
  label: string;
  help?: string;
  value: string;
  onChange: (name: string) => void;
};

/**
 * A vault secret taken by name. The picker lists names only, and falls back to typing one when
 * the user may not list the vault: the server still refuses a name the user may not reveal.
 */
export function SecretField({ id, label, help, value, onChange }: Props) {
  const { t } = useTranslation('tunnel');
  const view = usePermissionGate(SECRETS_PERM.VIEW);
  const reveal = usePermissionGate(SECRETS_PERM.REVEAL);
  const canList = view.allowed && reveal.allowed;
  const [manual, setManual] = useState(false);
  const { data: secrets = [] } = useVaultSecrets(canList && !manual);
  const typing = manual || !canList;

  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {typing ? (
        <Input id={id} value={value} autoComplete="off" onChange={(e) => onChange(e.target.value)} />
      ) : (
        <Select
          value={value}
          onChange={onChange}
          options={secrets.map((s) => ({ value: s.name, label: s.name, description: s.kind }))}
          placeholder={t('create.secretPlaceholder')}
          ariaLabel={label}
        />
      )}
      {help && <p className="text-xs text-muted-foreground">{help}</p>}
      {!canList && <p className="text-xs text-muted-foreground">{t('create.noSecretAccess')}</p>}
      {canList && (
        <Button type="button" variant="link" size="sm" className="justify-self-start px-0" onClick={() => setManual((m) => !m)}>
          {t('create.enterManually')}
        </Button>
      )}
    </div>
  );
}
