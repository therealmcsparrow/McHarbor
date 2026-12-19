// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { formatDate } from '@resources/utils/format';
import { FindingRowActions, type FindingActions } from '../components/FindingRowActions';
import type { LeakClass, LeakFinding, LeakStatus } from './useLeakscan';

const classVariant: Record<LeakClass, 'destructive' | 'info' | 'warning'> = {
  leak: 'destructive',
  delivered: 'info',
  old_value: 'warning',
};

const statusVariant: Record<LeakStatus, 'warning' | 'secondary' | 'success'> = {
  open: 'warning',
  acknowledged: 'secondary',
  resolved: 'success',
};

/** Where a finding is, from its location: never the text around the hit, which is not stored. */
export function useDescribeLocation() {
  const { t } = useTranslation('leakscan');
  return useCallback(
    (f: LeakFinding) => {
      const parts = [t(`kind.${f.kind}`), f.resourceName];
      if (f.location.field) parts.push(f.location.field);
      else if (f.location.path) parts.push(f.location.path);
      if (f.history && f.location.line) parts.push(t('location.line', { line: f.location.line }));
      if (f.location.timestamp) parts.push(t('location.at', { time: formatDate(f.location.timestamp) }));
      return parts.filter(Boolean).join(' · ');
    },
    [t],
  );
}

export function useFindingColumns(handlers: FindingActions) {
  const { t } = useTranslation('leakscan');
  const describe = useDescribeLocation();
  // The page passes a fresh handlers object every render; a ref keeps the defs memoised.
  const actions = useRef(handlers);
  useEffect(() => {
    actions.current = handlers;
  }, [handlers]);
  const stable = useMemo<FindingActions>(
    () => ({
      onAcknowledge: (f) => actions.current.onAcknowledge(f),
      onReplace: (f) => actions.current.onReplace(f),
    }),
    [],
  );

  return useMemo<ColumnDef<LeakFinding, unknown>[]>(
    () => [
      {
        id: 'secret',
        header: t('column.secret'),
        accessorFn: (f) => f.secretName,
        cell: ({ row }) => (
          <span className="flex flex-col">
            <span className="font-mono font-medium text-foreground">{row.original.secretName}</span>
            <span className="text-xs text-muted-foreground">
              {t('version', { version: row.original.secretVersion })} · {t(`variant.${row.original.variant}`)}
            </span>
          </span>
        ),
      },
      {
        id: 'class',
        header: t('column.class'),
        accessorFn: (f) => t(`class.${f.class}`),
        cell: ({ row }) => (
          <Badge variant={classVariant[row.original.class]} title={t(`classHint.${row.original.class}`)}>
            {t(`class.${row.original.class}`)}
          </Badge>
        ),
      },
      {
        id: 'where',
        header: t('column.where'),
        accessorFn: (f) => describe(f),
        cell: ({ row }) => <span className="text-sm">{describe(row.original)}</span>,
      },
      {
        id: 'firstSeen',
        header: t('column.firstSeen'),
        accessorFn: (f) => f.firstSeen,
        cell: ({ row }) => <span className="text-xs text-muted-foreground">{formatDate(row.original.firstSeen)}</span>,
      },
      {
        id: 'lastSeen',
        header: t('column.lastSeen'),
        accessorFn: (f) => f.lastSeen,
        cell: ({ row }) => <span className="text-xs text-muted-foreground">{formatDate(row.original.lastSeen)}</span>,
      },
      {
        id: 'status',
        header: t('column.status'),
        accessorFn: (f) => t(`status.${f.status}`),
        cell: ({ row }) => (
          <Badge
            variant={statusVariant[row.original.status]}
            title={row.original.ackReason ? t('acknowledgedBy', { reason: row.original.ackReason }) : undefined}
          >
            {t(`status.${row.original.status}`)}
          </Badge>
        ),
      },
      {
        id: 'actions',
        header: () => <span className="sr-only">{t('actions.rowActions')}</span>,
        enableSorting: false,
        cell: ({ row }) => <FindingRowActions finding={row.original} actions={stable} />,
      },
    ],
    [t, describe, stable],
  );
}
