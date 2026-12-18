// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconClock, IconCloudUpload, IconDownload, IconPlus, IconRefresh, IconTrash } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { TablePage } from '@resources/layout/TablePage';
import type { SearchMode } from '@resources/utils/search-filter';
import { DeployShipperDialog } from '../components/DeployShipperDialog';
import { RemoveShipperDialog } from '../components/RemoveShipperDialog';
import { RetentionDialog } from '../components/RetentionDialog';
import { StoreCard, statusLabel } from '../components/StoreCard';
import { useSelectedEnvironment } from '../environment';
import {
  useApplierLoaded,
  useApplyShipper,
  useDeployShipper,
  useDownloadManifest,
  useShippers,
  useStore,
} from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';
import type { ShipperRow } from '../types';

type Action = { kind: 'retention' | 'remove'; row: ShipperRow };

export default function LokiPage() {
  const { t } = useTranslation('loki');
  const env = useSelectedEnvironment();
  const store = useStore();
  const shippers = useShippers();
  const applier = useApplierLoaded();
  const apply = useApplyShipper();
  const redeploy = useDeployShipper();
  const download = useDownloadManifest();
  const [query, setQuery] = useState('');
  const [mode, setMode] = useState<SearchMode>('contains');
  const [deploying, setDeploying] = useState(false);
  const [action, setAction] = useState<Action | null>(null);
  const configured = store.data?.configured === true;

  const columns = useMemo<ColumnDef<ShipperRow, unknown>[]>(
    () => [
      {
        id: 'environment',
        header: t('columns.environment'),
        meta: { flex: true, sortValue: (r: ShipperRow) => r.environmentName },
        cell: ({ row }) => <span className="font-medium">{row.original.environmentName || row.original.environmentId}</span>,
      },
      {
        id: 'shipper',
        header: t('columns.shipper'),
        size: 160,
        cell: ({ row }) => {
          const kind = row.original.shipper?.kind;
          if (!kind) return <span className="text-muted-foreground">{t('shippers.none')}</span>;
          return <Badge variant="outline">{kind === 'kubernetes' ? t('kind.kubernetes') : t('kind.docker')}</Badge>;
        },
      },
      {
        id: 'status',
        header: t('columns.status'),
        size: 200,
        cell: ({ row }) =>
          row.original.shipper ? (
            <div className="flex items-center gap-2">
              <span className="text-sm">{statusLabel(t, row.original.shipper.status)}</span>
              <StatusError error={row.original.shipper.lastError ?? ''} title={t('shippers.errorTitle')} />
            </div>
          ) : null,
      },
      {
        id: 'retention',
        header: t('columns.retention'),
        size: 200,
        meta: { sortValue: (r: ShipperRow) => r.retentionDays },
        cell: ({ row }) =>
          row.original.retentionLocked ? (
            <span className="text-sm text-muted-foreground">{t('retention.readOnly')}</span>
          ) : (
            <span className="tabular-nums">{t('retention.days', { count: row.original.retentionDays })}</span>
          ),
      },
      {
        id: 'actions',
        header: () => <span className="ml-auto">{t('labels.actions', { ns: 'common' })}</span>,
        meta: { locked: true, noExport: true, label: t('labels.actions', { ns: 'common' }) },
        size: 200,
        cell: ({ row }) => {
          const r = row.original;
          const isK8s = r.shipper?.kind === 'kubernetes';
          return (
            <div className="flex justify-end gap-1">
              {!r.retentionLocked && (
                <Button variant="ghost" size="icon-sm" aria-label={t('actions.retention')} permission={LOKI_PERM.MANAGE}
                  permissionEnvironmentId={r.environmentId} onClick={() => setAction({ kind: 'retention', row: r })}>
                  <IconClock className="size-4" />
                </Button>
              )}
              {isK8s && applier.data === true && (
                <Button variant="ghost" size="icon-sm" aria-label={t('actions.apply')} permission={LOKI_PERM.MANAGE}
                  permissionEnvironmentId={r.environmentId} disabled={apply.isPending} onClick={() => apply.mutate(r.environmentId)}>
                  <IconCloudUpload className="size-4" />
                </Button>
              )}
              {isK8s && (
                <Button variant="ghost" size="icon-sm" aria-label={t('actions.manifest')} permission={LOKI_PERM.MANAGE}
                  permissionEnvironmentId={r.environmentId} onClick={() => download.mutate(r.environmentId)}>
                  <IconDownload className="size-4" />
                </Button>
              )}
              {r.shipper && (
                <Button variant="ghost" size="icon-sm" aria-label={t('actions.redeploy')} permission={LOKI_PERM.MANAGE}
                  permissionEnvironmentId={r.environmentId} disabled={redeploy.isPending}
                  onClick={() => redeploy.mutate({ env: r.environmentId, input: { kind: r.shipper?.kind ?? 'docker', target: r.shipper?.target ?? '' } })}>
                  <IconRefresh className="size-4" />
                </Button>
              )}
              {r.shipper && (
                <Button variant="ghost" size="icon-sm" aria-label={t('actions.removeShipper')} permission={LOKI_PERM.DELETE}
                  permissionEnvironmentId={r.environmentId} onClick={() => setAction({ kind: 'remove', row: r })}>
                  <IconTrash className="size-4" />
                </Button>
              )}
            </div>
          );
        },
      },
    ],
    [t, applier.data, apply, download, redeploy],
  );

  const closeAction = (isOpen: boolean) => !isOpen && setAction(null);

  return (
    <div className="flex h-full flex-col gap-4">
      {store.data && <StoreCard store={store.data} />}
      {configured && (
        <TablePage
          id="loki-shippers"
          title={t('page.title')}
          description={t('page.description')}
          search={{
            value: query,
            onChange: setQuery,
            mode,
            onModeChange: setMode,
            placeholder: t('shippers.searchPlaceholder'),
            fields: (r: ShipperRow) => [r.environmentName, r.environmentId, r.shipper?.kind ?? ''],
          }}
          toolbar={{
            columns: true,
            refresh: { onRefresh: () => void shippers.refetch(), isFetching: shippers.isFetching },
            actions: (
              <Button permission={LOKI_PERM.MANAGE} permissionEnvironmentId={env} onClick={() => setDeploying(true)}>
                <IconPlus className="size-4" />
                {t('shippers.deploy')}
              </Button>
            ),
          }}
          columns={columns}
          data={shippers.data ?? []}
          loading={shippers.isLoading}
          error={shippers.error}
          onRetry={() => void shippers.refetch()}
          empty={{ title: t('shippers.empty') }}
          getRowId={(row) => row.environmentId}
        />
      )}
      {deploying && (
        <DeployShipperDialog
          environmentId={env}
          open
          onOpenChange={setDeploying}
          needsSharedAck={
            store.data?.sharedTenant === true &&
            (shippers.data ?? []).some((r) => r.shipper && r.environmentId !== env)
          }
        />
      )}
      {action?.kind === 'retention' && <RetentionDialog row={action.row} open onOpenChange={closeAction} />}
      {action?.kind === 'remove' && (
        <RemoveShipperDialog row={action.row} open onOpenChange={closeAction} onSuccess={() => setAction(null)} />
      )}
    </div>
  );
}
