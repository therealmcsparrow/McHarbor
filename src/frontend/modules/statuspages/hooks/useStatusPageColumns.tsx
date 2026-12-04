// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { IconExternalLink, IconTrash } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { PERM } from '@core/auth/permissionKeys';
import type { StatusPage } from './useStatusPages';

type StatusPageColumnActions = {
  onEdit: (page: StatusPage) => void;
  onDelete: (page: StatusPage) => void;
  onDomain: (page: StatusPage) => void;
  onTogglePublished: (page: StatusPage) => void;
  busy: boolean;
};

export function useStatusPageColumns(handlers: StatusPageColumnActions) {
  const { t } = useTranslation('statuspages');
  // StatusPagesPage passes a fresh handlers object every render; reading it through a ref
  // keeps the columns memoised on `t` alone.
  const actions = useRef(handlers);
  useEffect(() => {
    actions.current = handlers;
  }, [handlers]);

  return useMemo<ColumnDef<StatusPage, unknown>[]>(
    () => [
      {
        id: 'title',
        header: t('column.title'),
        accessorFn: (row) => row.title,
        cell: ({ row }) => <span className="font-medium text-foreground">{row.original.title}</span>,
      },
      {
        id: 'address',
        header: t('column.address'),
        accessorFn: (row) => row.slug,
        cell: ({ row }) => <span className="font-mono text-xs">{`/status/${row.original.slug}`}</span>,
      },
      {
        id: 'domain',
        header: t('column.domain'),
        accessorFn: (row) => row.customHostname,
        cell: ({ row }) =>
          row.original.customHostname ? (
            <span className="inline-flex items-center gap-1.5">
              <span className="font-mono text-xs">{row.original.customHostname}</span>
              <StatusError error={row.original.hostnameDetail} />
            </span>
          ) : null,
      },
      { id: 'services', header: t('column.services'), accessorFn: (row) => row.items.length },
      {
        id: 'state',
        header: t('column.state'),
        accessorFn: (row) => (row.published ? t('state.published') : t('state.draft')),
        cell: ({ row }) => (
          <Badge variant={row.original.published ? 'success' : 'secondary'}>
            {row.original.published ? t('state.published') : t('state.draft')}
          </Badge>
        ),
      },
      {
        id: 'updated',
        header: t('column.updated'),
        accessorFn: (row) => row.updatedAt,
        cell: ({ row }) => <span className="text-xs text-muted-foreground">{formatDate(row.original.updatedAt)}</span>,
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <div className="flex items-center justify-end gap-1.5">
            {row.original.published && (
              <Button variant="ghost" size="icon" aria-label={t('action.open')} asChild>
                <a href={`/status/${row.original.slug}`} target="_blank" rel="noopener noreferrer">
                  <IconExternalLink className="size-4" aria-hidden="true" />
                </a>
              </Button>
            )}
            <Button
              variant="outline"
              size="sm"
              permission={PERM.STATUS_PAGES_MANAGE}
              disabled={actions.current.busy}
              onClick={() => actions.current.onTogglePublished(row.original)}
            >
              {row.original.published ? t('action.unpublish') : t('action.publish')}
            </Button>
            <Button
              variant="outline"
              size="sm"
              permission={PERM.STATUS_PAGES_MANAGE}
              onClick={() => actions.current.onDomain(row.original)}
            >
              {t('action.domain')}
            </Button>
            <Button
              variant="outline"
              size="sm"
              permission={PERM.STATUS_PAGES_MANAGE}
              onClick={() => actions.current.onEdit(row.original)}
            >
              {t('action.edit')}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('action.delete')}
              permission={PERM.STATUS_PAGES_MANAGE}
              onClick={() => actions.current.onDelete(row.original)}
            >
              <IconTrash className="size-4" aria-hidden="true" />
            </Button>
          </div>
        ),
      },
    ],
    [t],
  );
}
