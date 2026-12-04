// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { IconHistory, IconPlayerPlay, IconTrash, IconWebhook } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Button } from '@resources/components/ui/Button';
import { describeCron } from '@resources/utils/schedule';
import { formatDate } from '@resources/utils/format';
import { PERM } from '@core/auth/permissionKeys';
import { useEnvironmentStore } from '@resources/stores/environment';
import { BuildStatusBadge } from '../components/BuildStatusBadge';
import type { BuildDefinition, BuildRunStatus } from './useBuilds';

type BuildColumnActions = {
  onRun: (d: BuildDefinition) => void;
  onHistory: (d: BuildDefinition) => void;
  onWebhook: (d: BuildDefinition) => void;
  onEdit: (d: BuildDefinition) => void;
  onDelete: (d: BuildDefinition) => void;
  running: boolean;
};

export function useBuildColumns(handlers: BuildColumnActions) {
  const { t } = useTranslation('images');
  const { t: tCommon } = useTranslation('common');
  const environments = useEnvironmentStore((s) => s.environments);
  // BuildsPage passes a fresh handlers object every render; reading it through a ref keeps the
  // column defs memoised on t and environments only.
  const actions = useRef(handlers);
  useEffect(() => {
    actions.current = handlers;
  }, [handlers]);

  return useMemo<ColumnDef<BuildDefinition, unknown>[]>(
    () => [
      {
        id: 'name',
        header: t('builds.column.name'),
        accessorFn: (row) => row.name,
        cell: ({ row }) => (
          <div className="min-w-0">
            <p className="truncate font-medium text-foreground">{row.original.name}</p>
            <p className="truncate font-mono text-xs text-muted-foreground">
              {row.original.repoUrl}@{row.original.ref}
            </p>
          </div>
        ),
      },
      {
        id: 'repository',
        header: t('builds.column.repository'),
        accessorFn: (row) => row.repository,
        cell: ({ row }) => <span className="font-mono text-xs">{row.original.repository}</span>,
      },
      {
        id: 'builder',
        header: t('builds.column.builder'),
        accessorFn: (row) =>
          environments.find((env) => env.id === row.builderEnvironmentId)?.name ?? row.builderEnvironmentId,
      },
      {
        id: 'schedule',
        header: t('builds.column.schedule'),
        accessorFn: (row) => (row.scheduleEnabled ? describeCron(row.schedule, tCommon) : t('builds.manualOnly')),
        cell: ({ row }) =>
          row.original.scheduleEnabled ? (
            <div className="min-w-0">
              <p className="truncate text-sm">{describeCron(row.original.schedule, tCommon)}</p>
              <p className="truncate font-mono text-xs text-muted-foreground">{row.original.schedule}</p>
            </div>
          ) : (
            <span className="text-sm text-muted-foreground">{t('builds.manualOnly')}</span>
          ),
      },
      {
        id: 'status',
        header: t('builds.column.lastRun'),
        accessorFn: (row) => row.lastStatus,
        cell: ({ row }) => (
          <div className="flex items-center gap-2">
            <BuildStatusBadge state={row.original.lastStatus as BuildRunStatus | ''} />
            {row.original.lastRunAt && (
              <span className="text-xs text-muted-foreground">{formatDate(row.original.lastRunAt)}</span>
            )}
          </div>
        ),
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
              permission={PERM.BUILDS_MANAGE}
              disabled={actions.current.running}
              onClick={() => actions.current.onRun(row.original)}
            >
              <IconPlayerPlay className="size-4" aria-hidden="true" />
              {t('builds.run')}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('builds.history.open')}
              onClick={() => actions.current.onHistory(row.original)}
            >
              <IconHistory className="size-4" aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('builds.webhook.open')}
              permission={PERM.BUILDS_MANAGE}
              onClick={() => actions.current.onWebhook(row.original)}
            >
              <IconWebhook className="size-4" aria-hidden="true" />
            </Button>
            <Button
              variant="outline"
              size="sm"
              permission={PERM.BUILDS_MANAGE}
              onClick={() => actions.current.onEdit(row.original)}
            >
              {t('builds.edit')}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('actions.delete', { ns: 'common' })}
              permission={PERM.BUILDS_DELETE}
              onClick={() => actions.current.onDelete(row.original)}
            >
              <IconTrash className="size-4" aria-hidden="true" />
            </Button>
          </div>
        ),
      },
    ],
    [t, tCommon, environments],
  );
}
