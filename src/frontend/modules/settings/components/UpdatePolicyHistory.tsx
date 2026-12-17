// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { PERM } from '@core/auth/permissionKeys';
import { useApplyHeldUpdate, useUpdatePolicyHistory } from '../hooks/useContainerUpdateRunner';
import type { UpdateHealthOutcome, UpdateHistoryRow } from '../hooks/useUpdates';

const STATUS_VARIANT: Record<UpdateHistoryRow['status'], 'default' | 'secondary' | 'destructive'> = {
  success: 'default',
  skipped: 'secondary',
  failure: 'destructive',
  rolled_back: 'destructive',
};

function healthOutcomeText(outcome: UpdateHealthOutcome, t: TFunction<'settings'>): string {
  switch (outcome) {
    case 'unhealthy':
      return t('updates.history.health.unhealthy');
    case 'exited':
      return t('updates.history.health.exited');
    case 'restarting':
      return t('updates.history.health.restarting');
    case 'timeout':
      return t('updates.history.health.timeout');
    case 'cancelled':
      return t('updates.history.health.cancelled');
  }
}

function reasonText(row: UpdateHistoryRow, t: TFunction<'settings'>): string {
  const d = row.detail;
  if (!d) return t(`updates.history.status.${row.status}`);
  switch (d.reason) {
    case 'cooldown':
      return t('updates.history.reason.cooldown', { until: formatDate(d.until) });
    case 'scan_gate':
      return t('updates.history.reason.scan_gate', {
        baseCritical: d.base?.critical ?? 0,
        baseHigh: d.base?.high ?? 0,
        candCritical: d.cand?.critical ?? 0,
        candHigh: d.cand?.high ?? 0,
      });
    case 'updated':
    case 'pulled':
      return d.image ? t('updates.history.reason.moved', { image: d.image }) : t(`updates.history.reason.${d.reason}`);
    case 'override':
      return t('updates.history.reason.override', { actor: d.actor ?? '' });
    case 'health_failed':
      return d.health
        ? t('updates.history.reason.health_failed_outcome', { outcome: healthOutcomeText(d.health, t) })
        : t('updates.history.reason.health_failed');
    default:
      return t(`updates.history.reason.${d.reason}`);
  }
}

function canApplyAnyway(row: UpdateHistoryRow): boolean {
  return row.status === 'skipped' && !!row.detail?.env;
}

type Props = { policyId: string };

export function UpdatePolicyHistory({ policyId }: Props) {
  const { t } = useTranslation('settings');
  const historyQuery = useUpdatePolicyHistory(policyId, true);
  const apply = useApplyHeldUpdate(policyId);
  const [pending, setPending] = useState<UpdateHistoryRow | null>(null);

  if (historyQuery.isLoading) {
    return <p className="py-3 text-xs text-muted-foreground">{t('common.loading', { ns: 'common' })}</p>;
  }
  if (historyQuery.isError) {
    return <ErrorState error={historyQuery.error} onRetry={() => void historyQuery.refetch()} />;
  }
  const rows = historyQuery.data ?? [];
  if (rows.length === 0) {
    return <p className="py-3 text-xs text-muted-foreground">{t('updates.history.empty')}</p>;
  }

  return (
    <>
      <ul className="divide-y divide-border rounded-md border border-border" aria-label={t('updates.history.title')}>
        {rows.map((row) => (
          <li key={row.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-xs">
            <span className="w-36 shrink-0 text-muted-foreground">{formatDate(row.executedAt)}</span>
            <span className="font-medium text-foreground">{row.container}</span>
            {row.detail?.envName && <span className="text-muted-foreground">{row.detail.envName}</span>}
            <span className="flex items-center gap-1">
              <Badge variant={STATUS_VARIANT[row.status]}>{t(`updates.history.status.${row.status}`)}</Badge>
              <StatusError error={row.message} />
            </span>
            <span className="min-w-0 flex-1 text-muted-foreground">{reasonText(row, t)}</span>
            {canApplyAnyway(row) && (
              <Button variant="outline" size="sm" permission={PERM.UPDATES_MANAGE} onClick={() => setPending(row)}>
                {t('updates.history.applyAnyway')}
              </Button>
            )}
          </li>
        ))}
      </ul>
      <MutationConfirmDialog
        open={pending !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setPending(null);
        }}
        title={t('updates.history.confirmTitle', { container: pending?.container ?? '' })}
        description={t('updates.history.confirmDescription', { image: pending?.newImage ?? '' })}
        confirmLabel={t('updates.history.applyAnyway')}
        variant="caution"
        permission={PERM.UPDATES_MANAGE}
        mutation={apply}
        variables={pending?.id ?? ''}
      />
    </>
  );
}
