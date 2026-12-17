// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { IconTrash } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { describeCron } from '@resources/utils/schedule';
import { PERM } from '@core/auth/permissionKeys';
import type { ScanDigest } from './useScanDigests';

type DigestColumnActions = {
  onEdit: (digest: ScanDigest) => void;
  onDelete: (digest: ScanDigest) => void;
};

export function useScanDigestColumns(handlers: DigestColumnActions) {
  const { t } = useTranslation('security');
  const { t: tCommon } = useTranslation('common');
  // The page passes a fresh handlers object every render; reading it through a ref keeps the
  // column defs memoised on the translators alone.
  const actions = useRef(handlers);
  useEffect(() => {
    actions.current = handlers;
  }, [handlers]);

  return useMemo<ColumnDef<ScanDigest, unknown>[]>(() => {
    const lastRun = (d: ScanDigest) => {
      if (!d.lastResult) return t('scanDigests.last.never');
      if (d.lastResult.error) return t('scanDigests.last.failed');
      if (d.lastResult.skipped) return t('scanDigests.last.nothing');
      return t('scanDigests.last.sent', { count: d.lastResult.sent });
    };
    return [
      {
        id: 'name',
        header: t('scanDigests.column.name'),
        accessorFn: (d) => d.name,
        cell: ({ row }) => (
          <span className="inline-flex items-center gap-2">
            <span className="font-medium text-foreground">{row.original.name}</span>
            {!row.original.enabled && <Badge variant="secondary">{t('scanDigests.state.off')}</Badge>}
          </span>
        ),
      },
      {
        id: 'schedule',
        header: t('scanDigests.column.schedule'),
        accessorFn: (d) => describeCron(d.cron, tCommon),
        cell: ({ row }) => <span className="text-sm">{describeCron(row.original.cron, tCommon)}</span>,
      },
      {
        id: 'scope',
        header: t('scanDigests.column.scope'),
        accessorFn: (d) =>
          `${d.environments.length === 0 ? t('scanDigests.allEnvironments') : t('scanDigests.environmentCount', { count: d.environments.length })}, ${t(`scanDigests.severity.${d.severityFloor}`)}`,
      },
      {
        id: 'channels',
        header: t('scanDigests.column.channels'),
        accessorFn: (d) => d.channels.length,
      },
      {
        id: 'next',
        header: t('scanDigests.column.next'),
        accessorFn: (d) => (d.enabled && d.nextRunAt ? d.nextRunAt : ''),
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground">
            {row.original.enabled && row.original.nextRunAt ? formatDate(row.original.nextRunAt) : '—'}
          </span>
        ),
      },
      {
        id: 'last',
        header: t('scanDigests.column.last'),
        accessorFn: (d) => lastRun(d),
        cell: ({ row }) => {
          const d = row.original;
          const problem = d.lastResult?.error || d.lastResult?.failed?.join('\n') || '';
          return (
            <div className="flex items-center gap-2">
              <Badge variant={d.lastResult?.error ? 'destructive' : d.lastResult?.failed?.length ? 'warning' : 'secondary'}>
                {lastRun(d)}
              </Badge>
              <StatusError error={problem} />
              {d.lastResult?.at && (
                <span className="text-xs text-muted-foreground">{formatDate(d.lastResult.at)}</span>
              )}
            </div>
          );
        },
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <div className="flex items-center justify-end gap-1.5">
            <Button
              variant="outline"
              size="sm"
              permission={PERM.SCANS_DIGESTS_MANAGE}
              onClick={() => actions.current.onEdit(row.original)}
            >
              {t('scanDigests.action.edit')}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('scanDigests.action.delete')}
              permission={PERM.SCANS_DIGESTS_MANAGE}
              onClick={() => actions.current.onDelete(row.original)}
            >
              <IconTrash className="size-4" aria-hidden="true" />
            </Button>
          </div>
        ),
      },
    ];
  }, [t, tCommon]);
}
