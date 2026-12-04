// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MultiSelect } from '@resources/components/ui/MultiSelect';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import { BALANCE_PERM } from '../permissions';
import { BalanceBridgeFields } from './BalanceBridgeFields';
import { BalancePoolFields } from './BalancePoolFields';
import { useBalanceHosts, useSaveBalanceGroup } from '../hooks/useBalancing';
import { useHostEnvironmentNames } from '../hooks/useHostEnvironments';
import type { BalanceGroup, BalanceGroupInput, BalanceMode } from '../types-balance';

const MODES: BalanceMode[] = ['recommend', 'approval', 'automatic'];

const DEFAULT_WINDOW = '*/30 1-5 * * *';

function draftOf(group?: BalanceGroup): BalanceGroupInput {
  return {
    name: group?.name ?? '',
    environmentIds: group?.environmentIds ?? [],
    mode: group?.mode ?? 'recommend',
    // A recommend or approval group may be stored with an empty window, and the
    // server only accepts that while the mode is not automatic.
    windowCron: group?.windowCron || DEFAULT_WINDOW,
    enabled: group?.enabled ?? true,
    imbalanceThreshold: group?.imbalanceThreshold ?? 10,
    maxMoves: group?.maxMoves ?? 3,
    cpuWeightPct: group?.cpuWeightPct ?? 50,
    requireApproval: group?.requireApproval ?? false,
    defaultPool: group?.defaultPool,
    hostPools: group?.hostPools ?? {},
    bridgeMap: group?.bridgeMap ?? {},
    hostBridgeMaps: group?.hostBridgeMaps ?? {},
  };
}

/** Create or edit a balancing group: which hosts, how it acts, and when it may act alone. */
export function BalanceGroupDialog({ group, onClose }: { group?: BalanceGroup; onClose: () => void }) {
  const { t } = useTranslation('vm');
  const save = useSaveBalanceGroup();
  const hosts = useBalanceHosts();
  const names = useHostEnvironmentNames();
  const [draft, setDraft] = useState(() => draftOf(group));

  const patch = (next: Partial<BalanceGroupInput>) => setDraft((current) => ({ ...current, ...next }));
  const valid = draft.name.trim() !== '' && draft.environmentIds.length >= 2;

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{group ? t('balancing.form.editTitle') : t('balancing.form.createTitle')}</DialogTitle>
          <DialogDescription>{t('balancing.form.body')}</DialogDescription>
        </DialogHeader>

        <div className="grid gap-4">
          <div className="grid gap-1.5">
            <Label htmlFor="balance-name">{t('balancing.form.name')}</Label>
            <Input id="balance-name" value={draft.name} onChange={(evt) => patch({ name: evt.target.value })} />
          </div>

          <div className="grid gap-1.5">
            <Label>{t('balancing.form.hosts')}</Label>
            <MultiSelect
              value={draft.environmentIds}
              onChange={(environmentIds) => patch({ environmentIds })}
              ariaLabel={t('balancing.form.hosts')}
              placeholder={t('balancing.form.hostsPlaceholder')}
              options={(hosts.data ?? []).map((host) => ({
                value: host.environmentId,
                label: host.name || names.get(host.environmentId) || host.environmentId,
              }))}
            />
            <p className="text-xs text-muted-foreground">{t('balancing.form.hostsHelp')}</p>
          </div>

          <div className="grid gap-1.5">
            <Label>{t('balancing.mode.label')}</Label>
            <Select
              value={draft.mode}
              ariaLabel={t('balancing.mode.label')}
              options={MODES.map((mode) => ({ value: mode, label: t(`balancing.mode.${mode}`) }))}
              onChange={(mode) => patch({ mode: mode as BalanceMode })}
            />
            <p className="text-xs text-muted-foreground">{t(`balancing.mode.${draft.mode}Help`)}</p>
          </div>

          {draft.mode === 'automatic' && (
            <ReadableScheduleField
              value={draft.windowCron}
              label={t('balancing.form.window')}
              hint={t('balancing.form.windowHelp')}
              onChange={(windowCron) => patch({ windowCron })}
            />
          )}

          <div className="grid grid-cols-3 gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor="balance-threshold">{t('balancing.form.threshold')}</Label>
              <NumberInput
                id="balance-threshold"
                min={1}
                max={100}
                value={draft.imbalanceThreshold}
                onChange={(imbalanceThreshold) => patch({ imbalanceThreshold })}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="balance-max-moves">{t('balancing.form.maxMoves')}</Label>
              <NumberInput
                id="balance-max-moves"
                min={1}
                max={50}
                value={draft.maxMoves}
                onChange={(maxMoves) => patch({ maxMoves })}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="balance-cpu-weight">{t('balancing.form.cpuWeight')}</Label>
              <NumberInput
                id="balance-cpu-weight"
                min={0}
                max={100}
                value={draft.cpuWeightPct}
                onChange={(cpuWeightPct) => patch({ cpuWeightPct })}
              />
            </div>
          </div>
          <p className="-mt-2 text-xs text-muted-foreground">{t('balancing.form.tuningHelp')}</p>

          <BalancePoolFields draft={draft} hostName={(id) => names.get(id) ?? id} onChange={patch} />

          <BalanceBridgeFields draft={draft} hostName={(id) => names.get(id) ?? id} onChange={patch} />

          <div className="grid gap-1.5">
            <div className="flex items-center justify-between gap-3">
              <Label htmlFor="balance-require-approval">{t('balancing.form.requireApproval')}</Label>
              <Switch
                id="balance-require-approval"
                checked={draft.requireApproval}
                onCheckedChange={(requireApproval) => patch({ requireApproval })}
              />
            </div>
            <p className="text-xs text-muted-foreground">{t('balancing.form.requireApprovalHelp')}</p>
          </div>

          <div className="flex items-center justify-between gap-3">
            <Label htmlFor="balance-enabled">{t('balancing.form.enabled')}</Label>
            <Switch id="balance-enabled" checked={draft.enabled} onCheckedChange={(enabled) => patch({ enabled })} />
          </div>

          {save.isError && <Alert variant="destructive" description={save.error.message} />}
        </div>

        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={BALANCE_PERM.MANAGE}
            disabled={!valid || save.isPending}
            onClick={() => save.mutate({ id: group?.id, body: draft }, { onSuccess: onClose })}
          >
            {t('actions.save', { ns: 'common' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
