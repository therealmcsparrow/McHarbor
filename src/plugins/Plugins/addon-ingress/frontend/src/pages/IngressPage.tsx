// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPencil, IconPlus, IconTrash } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@resources/components/ui/Tabs';
import { PageHeader } from '@resources/layout/PageHeader';
import { TablePage } from '@resources/layout/TablePage';
import { formatDate } from '@resources/utils/format';
import type { SearchMode } from '@resources/utils/search-filter';
import { ControllerCard } from '../components/ControllerCard';
import { DeleteRouteDialog } from '../components/DeleteRouteDialog';
import { FirewallPanel } from '../components/FirewallPanel';
import { RouteDialog } from '../components/RouteDialog';
import { useControllerStatus, useRoutes } from '../hooks/useIngress';
import { INGRESS_PERM } from '../permissions';
import type { IngressRoute } from '../types';

const EXPIRY_WARN_DAYS = 14;

function CertCell({ route }: { route: IngressRoute }) {
  const { t } = useTranslation('ingress');
  if (!route.cert) return <Badge variant="secondary">{t('tls.none')}</Badge>;
  const soon = route.cert.daysLeft <= EXPIRY_WARN_DAYS;
  return (
    <div className="flex items-center gap-2">
      <Badge variant={soon ? 'warning' : 'success'}>{t('tls.valid')}</Badge>
      <span className="text-xs text-muted-foreground">
        {t('tls.expires', { date: formatDate(route.cert.notAfter), days: route.cert.daysLeft })}
      </span>
    </div>
  );
}

type IngressTab = 'routes' | 'firewall';

export default function IngressPage() {
  const { t } = useTranslation('ingress');
  const [tab, setTab] = useState<IngressTab>('routes');
  const routeCount = useControllerStatus().data?.routeCount ?? 0;

  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-4">
      <PageHeader title={t('page.title')} description={t('page.description', { count: routeCount })} />
      <Tabs value={tab} onValueChange={(value) => setTab(value === 'firewall' ? 'firewall' : 'routes')}>
        <TabsList aria-label={t('tabs.label')}>
          <TabsTrigger value="routes">{t('tabs.routes')}</TabsTrigger>
          <TabsTrigger value="firewall">{t('tabs.firewall')}</TabsTrigger>
        </TabsList>
        <TabsContent value="routes" className="flex min-h-0 flex-1 flex-col">
          <RoutesTab />
        </TabsContent>
        <TabsContent value="firewall" className="min-h-0 overflow-y-auto">
          <FirewallPanel />
        </TabsContent>
      </Tabs>
    </div>
  );
}

function RoutesTab() {
  const { t } = useTranslation('ingress');
  const controllerQuery = useControllerStatus();
  // ControllerCard is keyed on this, so its ACME email field reseeds from the
  // server after an install or uninstall.
  const installed = controllerQuery.data?.installed === true;
  const routes = useRoutes(controllerQuery.data !== undefined);
  const [query, setQuery] = useState('');
  const [searchMode, setSearchMode] = useState<SearchMode>('contains');
  const [editing, setEditing] = useState<IngressRoute | null>(null);
  const [formOpen, setFormOpen] = useState(false);
  const [deleting, setDeleting] = useState<IngressRoute | null>(null);

  const columns = useMemo<ColumnDef<IngressRoute, unknown>[]>(
    () => [
      {
        id: 'address',
        header: t('columns.address'),
        meta: { flex: true, sortValue: (r: IngressRoute) => r.host + r.pathPrefix },
        cell: ({ row }) => (
          <div className="flex items-center gap-2">
            <span className="truncate font-medium">{row.original.host + row.original.pathPrefix}</span>
            <StatusError error={row.original.lastError} title={t('route.errorTitle')} />
          </div>
        ),
      },
      {
        id: 'target',
        header: t('columns.target'),
        size: 200,
        meta: { sortValue: (r: IngressRoute) => r.target },
        cell: ({ row }) => (
          <span className="font-mono text-xs">
            {row.original.target}:{row.original.port}
          </span>
        ),
      },
      {
        id: 'options',
        header: t('columns.options'),
        size: 220,
        meta: { sortValue: (r: IngressRoute) => r.target },
        cell: ({ row }) => (
          <div className="flex flex-wrap gap-1">
            {row.original.redirectHttps && <Badge variant="outline">{t('options.redirect')}</Badge>}
            {row.original.hasAuth && <Badge variant="outline">{t('options.auth')}</Badge>}
            {row.original.allowIps.length > 0 && <Badge variant="outline">{t('options.allow')}</Badge>}
          </div>
        ),
      },
      {
        id: 'tls',
        header: t('columns.tls'),
        size: 280,
        meta: { sortValue: (r: IngressRoute) => r.cert?.notAfter ?? '' },
        cell: ({ row }) => <CertCell route={row.original} />,
      },
      {
        id: 'actions',
        header: () => <span className="ml-auto">{t('labels.actions', { ns: 'common' })}</span>,
        meta: { locked: true, noExport: true, label: t('labels.actions', { ns: 'common' }) },
        size: 90,
        cell: ({ row }) => (
          <div className="flex justify-end gap-1">
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('actions.edit')}
              permission={INGRESS_PERM.MANAGE}
              onClick={() => {
                setEditing(row.original);
                setFormOpen(true);
              }}
            >
              <IconPencil className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('actions.delete')}
              permission={INGRESS_PERM.DELETE}
              onClick={() => setDeleting(row.original)}
            >
              <IconTrash className="size-4" />
            </Button>
          </div>
        ),
      },
    ],
    [t],
  );

  return (
    <>
      <TablePage
        id="ingress-routes"
        title={t('page.title')}
        header={false}
        banner={controllerQuery.data ? <ControllerCard key={String(installed)} status={controllerQuery.data} /> : undefined}
        search={{
          value: query,
          onChange: setQuery,
          mode: searchMode,
          onModeChange: setSearchMode,
          placeholder: t('routes.searchPlaceholder'),
          fields: (r: IngressRoute) => [r.host, r.pathPrefix, r.target],
        }}
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void routes.refetch(), isFetching: routes.isFetching },
          actions: (
            <Button
              permission={INGRESS_PERM.MANAGE}
              onClick={() => {
                setEditing(null);
                setFormOpen(true);
              }}
            >
              <IconPlus className="size-4" />
              {t('routes.add')}
            </Button>
          ),
        }}
        columns={columns}
        data={routes.data ?? []}
        loading={controllerQuery.isLoading || routes.isLoading}
        error={controllerQuery.error ?? routes.error}
        onRetry={() => {
          void controllerQuery.refetch();
          void routes.refetch();
        }}
        empty={{ title: installed ? t('routes.empty') : t('routes.emptyNoController') }}
        getRowId={(row) => row.id}
      />
      <RouteDialog route={editing} open={formOpen} onOpenChange={setFormOpen} />
      {deleting && (
        <DeleteRouteDialog
          route={deleting}
          open
          onOpenChange={(next) => !next && setDeleting(null)}
          onSuccess={() => setDeleting(null)}
        />
      )}
    </>
  );
}
