// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { formatDate } from '@resources/utils/format';
import { useConfigRuns, type ConfigRunStatus } from '../hooks/useConfigSync';

const PAGE = 10;

const STATUS_VARIANT: Record<ConfigRunStatus, 'success' | 'destructive' | 'warning'> = {
  success: 'success',
  failed: 'destructive',
  error: 'destructive',
  refused: 'warning',
};

export function ConfigRunsCard() {
  const { t } = useTranslation('configsync');
  const [limit, setLimit] = useState(PAGE);
  const runs = useConfigRuns(limit);
  const items = runs.data?.items ?? [];

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('runs.title')}</CardTitle>
        <CardDescription>{t('runs.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        {runs.isLoading && <Spinner decorative />}
        {runs.isError && <ErrorState error={runs.error} onRetry={() => void runs.refetch()} />}
        {runs.data && items.length === 0 && <p className="text-sm text-muted-foreground">{t('runs.empty')}</p>}
        {items.length > 0 && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('runs.columns.when')}</TableHead>
                <TableHead>{t('runs.columns.user')}</TableHead>
                <TableHead>{t('runs.columns.status')}</TableHead>
                <TableHead>{t('runs.columns.changes')}</TableHead>
                <TableHead>{t('runs.columns.skipped')}</TableHead>
                <TableHead>{t('runs.columns.failed')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((run) => (
                <TableRow key={run.id}>
                  <TableCell>{formatDate(run.startedAt)}</TableCell>
                  <TableCell>{run.user}</TableCell>
                  <TableCell>
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge variant={STATUS_VARIANT[run.status]}>{t(`runs.status.${run.status}`)}</Badge>
                      {run.prune && <Badge variant="outline">{t('runs.prune')}</Badge>}
                      <StatusError error={run.error} />
                    </div>
                  </TableCell>
                  <TableCell>
                    {t('runs.changesValue', { created: run.created, changed: run.changed, deleted: run.deleted })}
                  </TableCell>
                  <TableCell>{run.skipped}</TableCell>
                  <TableCell>{run.failed}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        {runs.data && runs.data.total > items.length && (
          <Button variant="outline" onClick={() => setLimit((n) => n + PAGE)}>
            {t('runs.more', { shown: items.length, total: runs.data.total })}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}
