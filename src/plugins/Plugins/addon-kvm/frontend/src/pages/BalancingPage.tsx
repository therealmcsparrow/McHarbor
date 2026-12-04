// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPencil, IconPlus, IconTrash } from '@tabler/icons-react';
import { SubNav } from '@resources/components/SubNav';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { formatDate } from '@resources/utils/format';
import { BALANCE_PERM } from '../permissions';
import { useBalanceGroups, useDeleteBalanceGroup } from '../hooks/useBalancing';
import { useHostEnvironmentNames } from '../hooks/useHostEnvironments';
import { useVMs } from '../hooks/useVMs';
import { BalanceGroupDialog } from '../components/BalanceGroupDialog';
import { BalanceHistory } from '../components/BalanceHistory';
import { BalancePlanPanel } from '../components/BalancePlanPanel';
import { BalanceRulesPanel } from '../components/BalanceRulesPanel';
import type { BalanceGroup } from '../types-balance';

type Tab = 'plan' | 'rules' | 'history';
const TABS: Tab[] = ['plan', 'rules', 'history'];

/** The Balancing page: groups of hosts, and for the open one its plan, rules and history. */
export function BalancingPage() {
  const { t } = useTranslation('vm');
  const groups = useBalanceGroups();
  const vms = useVMs();
  const names = useHostEnvironmentNames();
  const remove = useDeleteBalanceGroup();

  const [openId, setOpenId] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>('plan');
  const [editing, setEditing] = useState<BalanceGroup | 'new' | null>(null);
  const [deleting, setDeleting] = useState<BalanceGroup | null>(null);

  const hostName = useCallback((id: string) => names.get(id) || id, [names]);
  const machines = useMemo(() => (vms.data ?? []).map((vm) => ({ id: vm.id, name: vm.name })), [vms.data]);
  const vmName = useCallback((id: string) => machines.find((m) => m.id === id)?.name ?? id, [machines]);

  const openGroup = (groups.data ?? []).find((group) => group.id === openId);

  return (
    <div className="flex h-full min-h-0 flex-col overflow-y-auto">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4">
        <div>
          <h2 className="text-lg font-semibold">{t('balancing.title')}</h2>
          <p className="text-sm text-muted-foreground">{t('balancing.description')}</p>
        </div>
        <Button permission={BALANCE_PERM.MANAGE} onClick={() => setEditing('new')}>
          <IconPlus className="mr-1.5 h-4 w-4" aria-hidden="true" />
          {t('balancing.newGroup')}
        </Button>
      </div>

      {groups.isLoading && <Spinner />}
      {groups.isError && <ErrorState error={groups.error} onRetry={() => void groups.refetch()} />}

      {groups.data && !openGroup && (
        <div className="p-5">
          {groups.data.length === 0 ? (
            <div className="space-y-1">
              <p className="font-medium">{t('balancing.emptyTitle')}</p>
              <p className="text-sm text-muted-foreground">{t('balancing.emptyBody')}</p>
            </div>
          ) : (
            <ul className="divide-y divide-border border border-border">
              {groups.data.map((group) => (
                <li key={group.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                  <Button variant="ghost" className="h-auto justify-start p-0" onClick={() => setOpenId(group.id)}>
                    <span className="text-left">
                      <span className="block font-medium">{group.name}</span>
                      <span className="block text-xs text-muted-foreground">
                        {t('balancing.hostCount', { count: group.environmentIds.length })} · {t('balancing.nextRun')}:{' '}
                        {group.nextRunAt ? formatDate(group.nextRunAt) : t('balancing.never')}
                      </span>
                    </span>
                  </Button>
                  <Badge variant={group.mode === 'automatic' ? 'warning' : 'secondary'}>
                    {t(`balancing.mode.${group.mode}`)}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {openGroup && (
        <div className="flex min-h-0 flex-col">
          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
            <div className="flex items-center gap-3">
              <Button variant="ghost" onClick={() => setOpenId(null)}>
                {t('balancing.back')}
              </Button>
              <h3 className="text-base font-semibold">{openGroup.name}</h3>
              <Badge variant="secondary">{t(`balancing.mode.${openGroup.mode}`)}</Badge>
            </div>
            <div className="flex gap-1">
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('balancing.editGroup')}
                permission={BALANCE_PERM.MANAGE}
                onClick={() => setEditing(openGroup)}
              >
                <IconPencil className="h-4 w-4" aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('balancing.deleteGroup')}
                permission={BALANCE_PERM.MANAGE}
                onClick={() => {
                  remove.reset();
                  setDeleting(openGroup);
                }}
              >
                <IconTrash className="h-4 w-4" aria-hidden="true" />
              </Button>
            </div>
          </div>
          {openGroup.lastError && (
            <div className="px-5">
              <Alert variant="destructive" description={openGroup.lastError} />
            </div>
          )}
          <div className="border-b border-border px-5 py-3">
            <SubNav
              items={TABS.map((id) => ({ id, label: t(`balancing.tabs.${id}`) }))}
              value={tab}
              onChange={setTab}
              ariaLabel={t('balancing.title')}
              idPrefix="balance-tab"
              controls="balance-panel"
            />
          </div>
          <div id="balance-panel">
            {tab === 'plan' && <BalancePlanPanel group={openGroup} hostName={hostName} vmName={vmName} />}
            {tab === 'rules' && <BalanceRulesPanel group={openGroup} machines={machines} />}
            {tab === 'history' && <BalanceHistory groupId={openGroup.id} hostName={hostName} />}
          </div>
        </div>
      )}

      {editing && (
        <BalanceGroupDialog group={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />
      )}

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(isOpen) => !isOpen && setDeleting(null)}
        title={t('balancing.delete.title', { name: deleting?.name ?? '' })}
        description={t('balancing.delete.body')}
        confirmLabel={t('balancing.deleteGroup')}
        permission={BALANCE_PERM.MANAGE}
        loading={remove.isPending}
        onConfirm={() =>
          deleting &&
          remove.mutate(deleting.id, {
            onSuccess: () => {
              setDeleting(null);
              setOpenId(null);
            },
          })
        }
      >
        {remove.isError && <Alert variant="destructive" description={remove.error.message} />}
      </ConfirmDialog>
    </div>
  );
}
