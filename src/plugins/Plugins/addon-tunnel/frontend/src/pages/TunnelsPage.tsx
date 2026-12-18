// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconEraser, IconList, IconPlus, IconShare, IconTrash } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { StatusError } from '@resources/components/ui/StatusError';
import { TablePage } from '@resources/layout/TablePage';
import type { SearchMode } from '@resources/utils/search-filter';
import { CreateTunnelDialog } from '../components/CreateTunnelDialog';
import { ExposeDialog } from '../components/ExposeDialog';
import { ExposuresDialog } from '../components/ExposuresDialog';
import { RemoveTunnelDialog } from '../components/RemoveTunnelDialog';
import { useSweep, useTunnels } from '../hooks/useTunnels';
import { TUNNEL_PERM } from '../permissions';
import type { Tunnel } from '../types';

type Action = { kind: 'expose' | 'exposures' | 'remove'; tunnel: Tunnel };

export default function TunnelsPage() {
  const { t } = useTranslation('tunnel');
  const tunnels = useTunnels();
  const sweep = useSweep();
  const [query, setQuery] = useState('');
  const [searchMode, setSearchMode] = useState<SearchMode>('contains');
  const [creating, setCreating] = useState(false);
  const [sweeping, setSweeping] = useState(false);
  const [action, setAction] = useState<Action | null>(null);

  const columns = useMemo<ColumnDef<Tunnel, unknown>[]>(
    () => [
      {
        id: 'name',
        header: t('columns.name'),
        meta: { flex: true, sortValue: (r: Tunnel) => r.name },
        cell: ({ row }) => (
          <div className="flex items-center gap-2">
            <span className="truncate font-medium">{row.original.name}</span>
            <StatusError error={row.original.lastError} title={t('tunnels.errorTitle')} />
          </div>
        ),
      },
      {
        id: 'provider',
        header: t('columns.provider'),
        size: 180,
        meta: { sortValue: (r: Tunnel) => r.provider },
        cell: ({ row }) => <Badge variant="outline">{t(`provider.${row.original.provider}`)}</Badge>,
      },
      {
        id: 'placement',
        header: t('columns.placement'),
        size: 200,
        meta: { sortValue: (r: Tunnel) => r.placement },
        cell: ({ row }) => (
          <span className="text-sm">
            {t(`placement.${row.original.placement}`)}
            {row.original.stack !== '' && <span className="text-muted-foreground"> · {row.original.stack}</span>}
          </span>
        ),
      },
      {
        id: 'state',
        header: t('columns.state'),
        size: 140,
        meta: { sortValue: (r: Tunnel) => r.state },
        cell: ({ row }) => (
          <Badge variant={row.original.state === 'running' ? 'success' : 'secondary'}>{t(`state.${row.original.state}`)}</Badge>
        ),
      },
      {
        id: 'exposed',
        header: t('columns.exposed'),
        size: 110,
        meta: { sortValue: (r: Tunnel) => r.exposures },
        cell: ({ row }) => <span className="tabular-nums">{row.original.exposures}</span>,
      },
      {
        id: 'actions',
        header: () => <span className="ml-auto">{t('labels.actions', { ns: 'common' })}</span>,
        meta: { locked: true, noExport: true, label: t('labels.actions', { ns: 'common' }) },
        size: 140,
        cell: ({ row }) => (
          <div className="flex justify-end gap-1">
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('actions.exposures')}
              permission={TUNNEL_PERM.VIEW}
              onClick={() => setAction({ kind: 'exposures', tunnel: row.original })}
            >
              <IconList className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('actions.expose')}
              permission={TUNNEL_PERM.MANAGE}
              onClick={() => setAction({ kind: 'expose', tunnel: row.original })}
            >
              <IconShare className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('actions.remove')}
              permission={TUNNEL_PERM.DELETE}
              onClick={() => setAction({ kind: 'remove', tunnel: row.original })}
            >
              <IconTrash className="size-4" />
            </Button>
          </div>
        ),
      },
    ],
    [t],
  );

  const onActionOpenChange = (next: boolean) => !next && setAction(null);

  return (
    <>
      <TablePage
        id="tunnels"
        title={t('page.title')}
        description={t('page.description', { count: tunnels.data?.length ?? 0 })}
        search={{
          value: query,
          onChange: setQuery,
          mode: searchMode,
          onModeChange: setSearchMode,
          placeholder: t('tunnels.searchPlaceholder'),
          fields: (r: Tunnel) => [r.name, r.provider, r.stack, r.zoneName, r.nodeName],
        }}
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void tunnels.refetch(), isFetching: tunnels.isFetching },
          actions: (
            <>
              <Button variant="outline" permission={TUNNEL_PERM.DELETE} onClick={() => setSweeping(true)}>
                <IconEraser className="size-4" />
                {t('tunnels.sweep')}
              </Button>
              <Button permission={TUNNEL_PERM.MANAGE} onClick={() => setCreating(true)}>
                <IconPlus className="size-4" />
                {t('tunnels.add')}
              </Button>
            </>
          ),
        }}
        columns={columns}
        data={tunnels.data ?? []}
        loading={tunnels.isLoading}
        error={tunnels.error}
        onRetry={() => void tunnels.refetch()}
        empty={{ title: t('tunnels.empty') }}
        getRowId={(row) => row.id}
      />
      <CreateTunnelDialog open={creating} onOpenChange={setCreating} />
      <MutationConfirmDialog
        open={sweeping}
        onOpenChange={setSweeping}
        title={t('sweep.title')}
        description={t('sweep.description')}
        confirmLabel={t('tunnels.sweep')}
        permission={TUNNEL_PERM.DELETE}
        mutation={sweep}
        variables={undefined}
      />
      {action?.kind === 'expose' && <ExposeDialog tunnel={action.tunnel} open onOpenChange={onActionOpenChange} />}
      {action?.kind === 'exposures' && <ExposuresDialog tunnel={action.tunnel} open onOpenChange={onActionOpenChange} />}
      {action?.kind === 'remove' && (
        <RemoveTunnelDialog tunnel={action.tunnel} open onOpenChange={onActionOpenChange} onSuccess={() => setAction(null)} />
      )}
    </>
  );
}
