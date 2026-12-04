// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlayerEject, IconPlus } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { TablePage } from '@resources/layout/TablePage';
import { formatDate } from '@resources/utils/format';
import type { SearchMode } from '@resources/utils/search-filter';
import { GenerateKubeDialog } from '../components/GenerateKubeDialog';
import { KubeDownDialog } from '../components/KubeDownDialog';
import { KubePlayDialog } from '../components/KubePlayDialog';
import { PodActionDialog, type DisruptiveAction } from '../components/PodActionDialog';
import { PodRowActions } from '../components/PodRowActions';
import { RemovePodDialog } from '../components/RemovePodDialog';
import { usePodmanStatus, usePods } from '../hooks/usePodman';
import { useNavParam } from '../nav';
import { PODMAN_PERM } from '../permissions';
import { REASON_KEYS } from '../reasons';
import type { Pod } from '../types';

function statusVariant(podStatus: string): 'success' | 'warning' | 'secondary' | 'destructive' {
  switch (podStatus.toLowerCase()) {
    case 'running':
      return 'success';
    case 'degraded':
    case 'paused':
      return 'warning';
    case 'error':
      return 'destructive';
    default:
      return 'secondary';
  }
}

export function PodsView() {
  const { t } = useTranslation('podman');
  const runtime = usePodmanStatus();
  const isPodman = runtime.data?.podman === true;
  const pods = usePods(isPodman);
  const linked = useNavParam('pod');
  const [query, setQuery] = useState(linked);
  // A palette link to another pod arrives through onNavigate while the page stays
  // mounted, so the filter follows each new ?pod= value, not only the first one.
  const [seenLinked, setSeenLinked] = useState(linked);
  if (linked !== seenLinked) {
    setSeenLinked(linked);
    setQuery(linked);
  }
  const [searchMode, setSearchMode] = useState<SearchMode>('contains');
  const [pending, setPending] = useState<{ pod: Pod; action: DisruptiveAction } | null>(null);
  const [removing, setRemoving] = useState<Pod | null>(null);
  const [generating, setGenerating] = useState<string | null>(null);
  const [playOpen, setPlayOpen] = useState(false);
  const [downOpen, setDownOpen] = useState(false);

  const columns = useMemo<ColumnDef<Pod, unknown>[]>(
    () => [
      {
        id: 'name',
        header: t('columns.name'),
        meta: { flex: true, sortValue: (p: Pod) => p.name },
        cell: ({ row }) => <span className="truncate font-medium">{row.original.name}</span>,
      },
      {
        id: 'status',
        header: t('columns.status'),
        size: 140,
        meta: { sortValue: (p: Pod) => p.status },
        cell: ({ row }) => <Badge variant={statusVariant(row.original.status)}>{row.original.status}</Badge>,
      },
      {
        id: 'containers',
        header: t('columns.containers'),
        size: 260,
        meta: { sortValue: (p: Pod) => p.containerCount },
        cell: ({ row }) => (
          <div className="flex flex-col gap-0.5">
            <span className="text-xs">
              {t('pods.running', { running: row.original.runningCount, total: row.original.containerCount })}
            </span>
            <span className="truncate font-mono text-xs text-muted-foreground">
              {row.original.containers.map((c) => c.name).join(', ')}
            </span>
          </div>
        ),
      },
      {
        id: 'created',
        header: t('columns.created'),
        size: 180,
        meta: { sortValue: (p: Pod) => p.created },
        cell: ({ row }) => <span className="text-xs">{formatDate(row.original.created)}</span>,
      },
      {
        id: 'actions',
        header: () => <span className="ml-auto">{t('labels.actions', { ns: 'common' })}</span>,
        meta: { locked: true, noExport: true, label: t('labels.actions', { ns: 'common' }) },
        size: 260,
        cell: ({ row }) => (
          <PodRowActions
            pod={row.original}
            onConfirm={(action) => setPending({ pod: row.original, action })}
            onRemove={() => setRemoving(row.original)}
            onGenerate={() => setGenerating(row.original.name)}
          />
        ),
      },
    ],
    [t],
  );

  const reason =
    runtime.data && !runtime.data.podman ? (REASON_KEYS[runtime.data.reason ?? ''] ?? 'unavailable.notPodman') : null;

  return (
    <>
      <TablePage
        id="podman-pods"
        title={t('page.title')}
        description={
          runtime.data?.apiVersion
            ? t('page.descriptionVersion', { count: pods.data?.length ?? 0, version: runtime.data.apiVersion })
            : t('page.description')
        }
        search={{
          value: query,
          onChange: setQuery,
          mode: searchMode,
          onModeChange: setSearchMode,
          placeholder: t('pods.searchPlaceholder'),
          fields: (p: Pod) => [p.name, p.id, p.status, ...p.containers.map((c) => c.name)],
        }}
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void pods.refetch(), isFetching: pods.isFetching },
          actions: (
            <div className="flex gap-2">
              <Button
                variant="outline"
                permission={PODMAN_PERM.KUBE_DELETE}
                disabled={!isPodman}
                onClick={() => setDownOpen(true)}
              >
                <IconPlayerEject className="size-4" />
                {t('kube.down')}
              </Button>
              <Button permission={PODMAN_PERM.KUBE_MANAGE} disabled={!isPodman} onClick={() => setPlayOpen(true)}>
                <IconPlus className="size-4" />
                {t('kube.play')}
              </Button>
            </div>
          ),
        }}
        columns={columns}
        data={isPodman ? (pods.data ?? []) : []}
        loading={runtime.isLoading || pods.isLoading}
        error={runtime.error ?? pods.error}
        onRetry={() => {
          void runtime.refetch();
          void pods.refetch();
        }}
        empty={
          reason
            ? { title: t('unavailable.title'), description: t(reason) }
            : { title: t('pods.empty'), description: t('pods.emptyDescription') }
        }
        getRowId={(row) => row.id}
      />
      {pending && (
        <PodActionDialog
          podName={pending.pod.name}
          action={pending.action}
          open
          onOpenChange={(next) => !next && setPending(null)}
          onSuccess={() => setPending(null)}
        />
      )}
      {removing && (
        <RemovePodDialog
          podName={removing.name}
          open
          onOpenChange={(next) => !next && setRemoving(null)}
          onSuccess={() => setRemoving(null)}
        />
      )}
      <GenerateKubeDialog podName={generating} onClose={() => setGenerating(null)} />
      <KubePlayDialog open={playOpen} onOpenChange={setPlayOpen} />
      {downOpen && <KubeDownDialog open onOpenChange={setDownOpen} />}
    </>
  );
}
