// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { IconPlus, IconTrash } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import type { BalanceGroupInput } from '../types-balance';

interface Row {
  key: number;
  from: string;
  to: string;
}

let nextKey = 0;

function rowsOf(map: Record<string, string> | undefined): Row[] {
  return Object.entries(map ?? {}).map(([from, to]) => ({ key: nextKey++, from, to }));
}

// A half-typed row stays on screen but is left out of the map, because
// validBridgeMap in balance_bridges.go refuses a pair with one side blank.
function mapOf(rows: Row[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const row of rows) {
    if (row.from.trim() !== '' && row.to.trim() !== '') out[row.from.trim()] = row.to.trim();
  }
  return out;
}

function MapEditor({
  label,
  idKey,
  map,
  onChange,
}: {
  label: string;
  idKey: string;
  map: Record<string, string> | undefined;
  onChange: (map: Record<string, string>) => void;
}) {
  const { t } = useTranslation('vm');
  const [rows, setRows] = useState(() => rowsOf(map));
  const update = (next: Row[]) => {
    setRows(next);
    onChange(mapOf(next));
  };
  return (
    <div className="grid gap-1.5">
      <p className="text-sm">{label}</p>
      {rows.map((row, index) => (
        <div key={row.key} className="grid grid-cols-[1fr_1fr_auto] gap-2">
          <Input
            id={`${idKey}-from-${index}`}
            value={row.from}
            aria-label={t('balancing.form.bridgeSource')}
            placeholder={t('balancing.form.bridgeSource')}
            onChange={(evt) => update(rows.map((r) => (r.key === row.key ? { ...r, from: evt.target.value } : r)))}
          />
          <Input
            value={row.to}
            aria-label={t('balancing.form.bridgeTarget')}
            placeholder={t('balancing.form.bridgeTarget')}
            onChange={(evt) => update(rows.map((r) => (r.key === row.key ? { ...r, to: evt.target.value } : r)))}
          />
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('balancing.form.bridgeRemove')}
            onClick={() => update(rows.filter((r) => r.key !== row.key))}
          >
            <IconTrash className="size-4" />
          </Button>
        </div>
      ))}
      <div>
        <Button variant="outline" size="sm" onClick={() => update([...rows, { key: nextKey++, from: '', to: '' }])}>
          <IconPlus className="size-4" />
          {t('balancing.form.bridgeAdd')}
        </Button>
      </div>
    </div>
  );
}

/** Optional bridge renames for hosts that call the same network by another name: one set for all hosts, one per target host. */
export function BalanceBridgeFields({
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
      <legend className="px-1 text-sm font-medium">{t('balancing.form.bridgesTitle')}</legend>
      <p className="text-xs text-muted-foreground">{t('balancing.form.bridgesHelp')}</p>
      <MapEditor
        label={t('balancing.form.bridgeAllHosts')}
        idKey="balance-bridge-all"
        map={draft.bridgeMap}
        onChange={(bridgeMap) => onChange({ bridgeMap })}
      />
      {draft.environmentIds.map((id) => (
        <MapEditor
          key={id}
          label={t('balancing.form.bridgeHost', { name: hostName(id) })}
          idKey={`balance-bridge-${id}`}
          map={draft.hostBridgeMaps?.[id]}
          onChange={(map) => onChange({ hostBridgeMaps: { ...draft.hostBridgeMaps, [id]: map } })}
        />
      ))}
    </fieldset>
  );
}
