// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Card, CardContent, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatBytes, formatDate } from '@resources/utils/format';
import { LEAK_KINDS, useLeakRuns, type LeakRun } from '../hooks/useLeakscan';

const statusVariant = { queued: 'secondary', running: 'info', done: 'success', failed: 'destructive' } as const;

/** Recent runs; a partial or failing run shows which sources, behind the row's error icon. */
export function LeakRunsCard() {
  const { t } = useTranslation('leakscan');
  const runs = useLeakRuns();
  const kinds = (list: string[]) =>
    list
      .map((k) => {
        const kind = LEAK_KINDS.find((x) => x === k);
        return kind ? t(`kind.${kind}`) : t('runs.internal');
      })
      .join(', ');
  const problem = (r: LeakRun) =>
    r.failed.length || r.remainder.length
      ? t('runs.problem', { failed: kinds(r.failed) || '—', remainder: kinds(r.remainder) || '—' })
      : '';

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('runs.title')}</CardTitle>
      </CardHeader>
      <CardContent>
        {runs.isError ? (
          <ErrorState error={runs.error} onRetry={() => void runs.refetch()} />
        ) : runs.isLoading ? (
          <div className="flex justify-center py-4">
            <Spinner />
          </div>
        ) : (runs.data ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('runs.empty')}</p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs text-muted-foreground">
                <th className="py-1 font-medium">{t('runs.column.started')}</th>
                <th className="py-1 font-medium">{t('runs.column.trigger')}</th>
                <th className="py-1 font-medium">{t('runs.column.status')}</th>
                <th className="py-1 font-medium">{t('runs.column.bytes')}</th>
                <th className="py-1 font-medium">{t('runs.column.found')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {(runs.data ?? []).map((r) => (
                <tr key={r.id}>
                  <td className="py-1.5">{formatDate(r.startedAt)}</td>
                  <td className="py-1.5">
                    {t(`runs.trigger.${r.trigger === 'schedule' || r.trigger === 'test' ? r.trigger : 'manual'}`)}
                  </td>
                  <td className="py-1.5">
                    <span className="flex items-center gap-2">
                      <Badge variant={statusVariant[r.status]}>{t(`runs.status.${r.status}`)}</Badge>
                      {r.partial && <Badge variant="warning">{t('runs.partial')}</Badge>}
                      <StatusError error={problem(r)} />
                    </span>
                  </td>
                  <td className="py-1.5">{formatBytes(r.bytesScanned)}</td>
                  <td className="py-1.5">{r.findingsNew}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </CardContent>
    </Card>
  );
}
