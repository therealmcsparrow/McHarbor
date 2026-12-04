// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { TablePage } from '@resources/layout/TablePage';
import { formatDate } from '@resources/utils/format';
import type { SearchMode } from '@resources/utils/search-filter';
import { QuadletEditorDialog } from '../components/QuadletEditorDialog';
import { QuadletRowActions } from '../components/QuadletRowActions';
import { QuadletStopDialog } from '../components/QuadletStopDialog';
import { RemoveQuadletDialog } from '../components/RemoveQuadletDialog';
import { useQuadlets } from '../hooks/useQuadlets';
import { PODMAN_PERM } from '../permissions';
import { REASON_KEYS } from '../reasons';
import type { QuadletUnit } from '../types';

// systemd's ActiveState values, mapped to literal keys so every one is checkable.
const STATE_KEYS: Record<string, string> = {
  active: 'quadlets.state.active',
  activating: 'quadlets.state.activating',
  deactivating: 'quadlets.state.deactivating',
  inactive: 'quadlets.state.inactive',
  failed: 'quadlets.state.failed',
};

const KIND_KEYS: Record<QuadletUnit['kind'], string> = {
  container: 'quadlets.kind.container',
  pod: 'quadlets.kind.pod',
  kube: 'quadlets.kind.kube',
};

function stateVariant(state: string | undefined): 'success' | 'warning' | 'secondary' | 'destructive' {
  switch (state) {
    case 'active':
      return 'success';
    case 'activating':
    case 'deactivating':
      return 'warning';
    case 'failed':
      return 'destructive';
    default:
      return 'secondary';
  }
}

export function QuadletsView() {
  const { t } = useTranslation('podman');
  const quadlets = useQuadlets(true);
  const [query, setQuery] = useState('');
  const [searchMode, setSearchMode] = useState<SearchMode>('contains');
  const [editor, setEditor] = useState<{ editing: string | null } | null>(null);
  const [stopping, setStopping] = useState<QuadletUnit | null>(null);
  const [removing, setRemoving] = useState<QuadletUnit | null>(null);
  const list = quadlets.data;
  const available = list?.available === true;

  const columns = useMemo<ColumnDef<QuadletUnit, unknown>[]>(
    () => [
      {
        id: 'name',
        header: t('columns.name'),
        meta: { flex: true, sortValue: (u: QuadletUnit) => u.name },
        cell: ({ row }) => <span className="truncate font-mono text-sm">{row.original.name}</span>,
      },
      {
        id: 'kind',
        header: t('columns.kind'),
        size: 140,
        meta: { sortValue: (u: QuadletUnit) => u.kind },
        cell: ({ row }) => <span className="text-xs">{t(KIND_KEYS[row.original.kind])}</span>,
      },
      {
        id: 'service',
        header: t('columns.service'),
        size: 220,
        meta: { sortValue: (u: QuadletUnit) => u.service },
        cell: ({ row }) => <span className="truncate font-mono text-xs">{row.original.service}</span>,
      },
      {
        id: 'state',
        header: t('columns.state'),
        size: 140,
        meta: { sortValue: (u: QuadletUnit) => u.activeState ?? '' },
        cell: ({ row }) => (
          <Badge variant={stateVariant(row.original.activeState)}>
            {t(STATE_KEYS[row.original.activeState ?? ''] ?? 'quadlets.state.unknown')}
          </Badge>
        ),
      },
      {
        id: 'modified',
        header: t('columns.modified'),
        size: 180,
        meta: { sortValue: (u: QuadletUnit) => u.modTime ?? '' },
        cell: ({ row }) => (
          <span className="text-xs">{row.original.modTime ? formatDate(row.original.modTime) : ''}</span>
        ),
      },
      {
        id: 'actions',
        header: () => <span className="ml-auto">{t('labels.actions', { ns: 'common' })}</span>,
        meta: { locked: true, noExport: true, label: t('labels.actions', { ns: 'common' }) },
        size: 160,
        cell: ({ row }) => (
          <QuadletRowActions
            unit={row.original}
            onEdit={() => setEditor({ editing: row.original.name })}
            onStop={() => setStopping(row.original)}
            onRemove={() => setRemoving(row.original)}
          />
        ),
      },
    ],
    [t],
  );

  const reason = list && !available ? (REASON_KEYS[list.reason ?? ''] ?? 'unavailable.quadletsNeedAgent') : null;

  return (
    <>
      <TablePage
        id="podman-quadlets"
        title={t('quadlets.title')}
        description={list?.rootless ? t('quadlets.descriptionRootless') : t('quadlets.description')}
        search={{
          value: query,
          onChange: setQuery,
          mode: searchMode,
          onModeChange: setSearchMode,
          placeholder: t('quadlets.searchPlaceholder'),
          fields: (u: QuadletUnit) => [u.name, u.service, u.kind],
        }}
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void quadlets.refetch(), isFetching: quadlets.isFetching },
          actions: (
            <Button
              permission={PODMAN_PERM.QUADLETS_MANAGE}
              disabled={!available}
              onClick={() => setEditor({ editing: null })}
            >
              <IconPlus className="size-4" />
              {t('quadlets.new')}
            </Button>
          ),
        }}
        columns={columns}
        data={available ? list.units : []}
        loading={quadlets.isLoading}
        error={quadlets.error}
        onRetry={() => void quadlets.refetch()}
        empty={
          reason
            ? { title: t('quadlets.unavailableTitle'), description: t(reason) }
            : { title: t('quadlets.empty'), description: t('quadlets.emptyDescription') }
        }
        getRowId={(row) => row.name}
      />
      <QuadletEditorDialog
        editing={editor?.editing ?? null}
        open={editor !== null}
        onOpenChange={(next) => !next && setEditor(null)}
      />
      {stopping && (
        <QuadletStopDialog
          unitName={stopping.name}
          service={stopping.service}
          open
          onOpenChange={(next) => !next && setStopping(null)}
          onSuccess={() => setStopping(null)}
        />
      )}
      {removing && (
        <RemoveQuadletDialog
          unitName={removing.name}
          service={removing.service}
          open
          onOpenChange={(next) => !next && setRemoving(null)}
          onSuccess={() => setRemoving(null)}
        />
      )}
    </>
  );
}
