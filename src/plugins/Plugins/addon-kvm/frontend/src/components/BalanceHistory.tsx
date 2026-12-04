// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { useBalanceMoves } from '../hooks/useBalancing';
import type { BalanceHistoryMove } from '../types-balance';

const STATUS_VARIANT: Record<BalanceHistoryMove['status'], 'success' | 'destructive' | 'warning' | 'secondary'> = {
  completed: 'success',
  failed: 'destructive',
  running: 'warning',
  queued: 'secondary',
};

/** Every move a group made or attempted, newest first, with the failure behind an icon. */
export function BalanceHistory({ groupId, hostName }: { groupId: string; hostName: (id: string) => string }) {
  const { t } = useTranslation('vm');
  const moves = useBalanceMoves(groupId);

  if (moves.isLoading) return <Spinner />;
  if (moves.isError) return <ErrorState error={moves.error} onRetry={() => void moves.refetch()} />;
  if ((moves.data ?? []).length === 0) {
    return <p className="p-5 text-sm text-muted-foreground">{t('balancing.history.empty')}</p>;
  }

  return (
    <div className="overflow-x-auto p-5">
      <table className="w-full text-sm">
        <thead className="text-left text-xs text-muted-foreground">
          <tr>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.history.columns.machine')}</th>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.history.columns.route')}</th>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.history.columns.by')}</th>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.history.columns.status')}</th>
            <th className="py-1.5 font-medium">{t('balancing.history.columns.when')}</th>
          </tr>
        </thead>
        <tbody>
          {(moves.data ?? []).map((move) => (
            <tr key={move.id} className="border-t border-border">
              <td className="py-1.5 pr-3 font-medium">{move.vmName}</td>
              <td className="py-1.5 pr-3">
                {hostName(move.from)} → {hostName(move.to)}
              </td>
              <td className="py-1.5 pr-3">{t(`balancing.history.trigger.${move.trigger}`)}</td>
              <td className="py-1.5 pr-3">
                <div className="flex items-center gap-2">
                  <Badge variant={STATUS_VARIANT[move.status]}>{t(`balancing.history.status.${move.status}`)}</Badge>
                  <StatusError error={move.error} />
                </div>
              </td>
              <td className="py-1.5">{formatDate(move.createdAt)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
