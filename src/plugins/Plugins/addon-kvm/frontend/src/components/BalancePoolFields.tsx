// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import type { BalanceGroupInput, BalancePool } from '../types-balance';

const BACKENDS = ['dir', 'zfs', 'lvm', 'btrfs'];
const EMPTY: BalancePool = { id: '', backend: 'dir', target: '' };

function PoolRow({
  label,
  idKey,
  pool,
  onChange,
}: {
  label: string;
  idKey: string;
  pool: BalancePool | undefined;
  onChange: (pool: BalancePool) => void;
}) {
  const { t } = useTranslation('vm');
  const value = pool ?? EMPTY;
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={`${idKey}-id`}>{label}</Label>
      <div className="grid grid-cols-[1fr_7rem_2fr] gap-2">
        <Input
          id={`${idKey}-id`}
          value={value.id}
          aria-label={t('balancing.form.poolId')}
          placeholder={t('balancing.form.poolId')}
          onChange={(evt) => onChange({ ...value, id: evt.target.value })}
        />
        <Select
          value={value.backend}
          ariaLabel={t('balancing.form.poolBackend')}
          options={BACKENDS.map((backend) => ({ value: backend, label: backend }))}
          onChange={(backend) => onChange({ ...value, backend })}
        />
        <Input
          value={value.target}
          aria-label={t('balancing.form.poolTarget')}
          placeholder={t('balancing.form.poolTarget')}
          onChange={(evt) => onChange({ ...value, target: evt.target.value })}
        />
      </div>
    </div>
  );
}

/** Optional target storage pools: one default and one per host, so an empty host can receive machines. */
export function BalancePoolFields({
  draft,
  hostName,
  onChange,
}: {
  draft: BalanceGroupInput;
  hostName: (id: string) => string;
  onChange: (next: Partial<BalanceGroupInput>) => void;
}) {
  const { t } = useTranslation('vm');
  return (
    <fieldset className="grid gap-3 rounded-md border border-border p-3">
      <legend className="px-1 text-sm font-medium">{t('balancing.form.poolsTitle')}</legend>
      <p className="text-xs text-muted-foreground">{t('balancing.form.poolsHelp')}</p>
      <PoolRow
        label={t('balancing.form.poolDefault')}
        idKey="balance-pool-default"
        pool={draft.defaultPool}
        onChange={(defaultPool) => onChange({ defaultPool })}
      />
      {draft.environmentIds.map((id) => (
        <PoolRow
          key={id}
          label={t('balancing.form.poolHost', { name: hostName(id) })}
          idKey={`balance-pool-${id}`}
          pool={draft.hostPools?.[id]}
          onChange={(pool) => onChange({ hostPools: { ...draft.hostPools, [id]: pool } })}
        />
      ))}
    </fieldset>
  );
}
