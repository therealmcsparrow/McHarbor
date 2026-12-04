// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconRefresh } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { BALANCE_PERM, VM_PERM } from '../permissions';
import { useApplyBalance, useBalancePlan } from '../hooks/useBalancing';
import { HostLoadTable, PlanNotes } from './BalancePlanParts';
import type { BalanceGroup } from '../types-balance';

/**
 * What the group would move now, with the predicted effect.
 *
 * Applying is an approval: the moves sent are the ones shown, and the server drops any that the
 * plan no longer proposes, so a stale screen cannot migrate something nobody looked at.
 */
export function BalancePlanPanel({
  group,
  hostName,
  vmName,
}: {
  group: BalanceGroup;
  hostName: (id: string) => string;
  vmName: (id: string) => string;
}) {
  const { t } = useTranslation('vm');
  const plan = useBalancePlan(group.id, true);
  const apply = useApplyBalance();
  const [confirming, setConfirming] = useState(false);

  if (plan.isLoading) return <Spinner />;
  if (plan.isError || !plan.data) return <ErrorState error={plan.error} onRetry={() => void plan.refetch()} />;

  const data = plan.data;
  const moves = data.moves;
  const recommendOnly = group.mode === 'recommend';
  const applied = apply.data;

  return (
    <div className="space-y-5 p-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs text-muted-foreground">{t('balancing.plan.score')}</p>
          <p className="text-2xl font-semibold">
            {data.scoreBefore.toFixed(1)}
            {moves.length > 0 && <span className="text-success"> → {data.scoreAfter.toFixed(1)}</span>}
          </p>
          <p className="text-xs text-muted-foreground">{t('balancing.plan.scoreHelp')}</p>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => void plan.refetch()} disabled={plan.isFetching}>
            <IconRefresh className="mr-1.5 h-4 w-4" aria-hidden="true" />
            {t('balancing.plan.refresh')}
          </Button>
          <Button
            permission={[BALANCE_PERM.MANAGE, VM_PERM.MIGRATE]}
            disabled={recommendOnly || moves.length === 0}
            onClick={() => {
              apply.reset();
              setConfirming(true);
            }}
          >
            {t('balancing.plan.apply', { count: moves.length })}
          </Button>
        </div>
      </div>

      {recommendOnly && moves.length > 0 && <Alert variant="info" description={t('balancing.plan.recommendOnly')} />}
      {applied && (
        <Alert
          variant="success"
          description={
            <>
              {applied.proposalId
                ? t('balancing.plan.queued', { count: applied.accepted.length })
                : t('balancing.plan.started', { count: applied.accepted.length })}
              {applied.stale.length > 0 && ` ${t('balancing.plan.stale', { count: applied.stale.length })}`}
            </>
          }
        />
      )}

      {moves.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('balancing.plan.balanced')}</p>
      ) : (
        <section aria-label={t('balancing.plan.movesHeading')} className="space-y-2">
          <h3 className="text-sm font-medium">{t('balancing.plan.movesHeading')}</h3>
          <ul className="divide-y divide-border border border-border">
            {moves.map((move) => (
              <li key={move.vmId} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm">
                <span>
                  <span className="font-medium">{move.vmName}</span>{' '}
                  <span className="text-muted-foreground">
                    {hostName(move.from)} → {hostName(move.to)} (
                    {t(move.live ? 'balancing.plan.live' : 'balancing.plan.cold')})
                  </span>
                </span>
                <span className="text-xs text-muted-foreground">
                  {t(`balancing.plan.why.${move.reason}`)} · {move.scoreBefore.toFixed(1)} →{' '}
                  {move.scoreAfter.toFixed(1)}
                </span>
                {move.unverified && move.unverified.length > 0 && (
                  <span className="w-full text-xs text-warning">
                    {t('balancing.plan.unverified', { links: move.unverified.join(', ') })}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-label={t('balancing.plan.hostsHeading')} className="space-y-2">
        <h3 className="text-sm font-medium">{t('balancing.plan.hostsHeading')}</h3>
        <HostLoadTable plan={data} hostName={hostName} />
      </section>

      <PlanNotes plan={data} vmName={vmName} />

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t('balancing.plan.confirmTitle', { count: moves.length })}
        description={t('balancing.plan.confirmBody')}
        confirmLabel={t('balancing.plan.confirm')}
        variant="caution"
        permission={[BALANCE_PERM.MANAGE, VM_PERM.MIGRATE]}
        loading={apply.isPending}
        onConfirm={() =>
          apply.mutate(
            { id: group.id, moves: moves.map((move) => ({ vmId: move.vmId, to: move.to })) },
            { onSuccess: () => setConfirming(false) },
          )
        }
      >
        {apply.isError && <Alert variant="destructive" description={apply.error.message} />}
      </ConfirmDialog>
    </div>
  );
}
