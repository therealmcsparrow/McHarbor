// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { TablePage } from '@resources/layout/TablePage';
import { PERM } from '@core/auth/permissionKeys';
import { usePublishStatusPage, useStatusPages, type StatusPage } from '../hooks/useStatusPages';
import { useStatusPageColumns } from '../hooks/useStatusPageColumns';
import { StatusPageEditorDialog } from '../components/StatusPageEditorDialog';
import { StatusPageHostnameDialog } from '../components/StatusPageHostnameDialog';
import { DeleteStatusPageDialog } from '../components/DeleteStatusPageDialog';

export default function StatusPagesPage() {
  const { t } = useTranslation('statuspages');
  const pages = useStatusPages();
  const publish = usePublishStatusPage();
  const [editing, setEditing] = useState<StatusPage | null>(null);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<StatusPage | null>(null);
  const [domainOf, setDomainOf] = useState<StatusPage | null>(null);

  const columns = useStatusPageColumns({
    onEdit: setEditing,
    onDelete: setDeleting,
    onDomain: setDomainOf,
    onTogglePublished: (page) => publish.mutate({ id: page.id, published: !page.published }),
    busy: publish.isPending,
  });

  if (pages.isError) {
    return <ErrorState error={pages.error} onRetry={() => void pages.refetch()} />;
  }

  return (
    <>
      <TablePage
        id="status-pages"
        title={t('title')}
        description={t('description')}
        actions={
          <Button permission={PERM.STATUS_PAGES_MANAGE} onClick={() => setCreating(true)}>
            <IconPlus className="size-4" aria-hidden="true" />
            {t('create')}
          </Button>
        }
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void pages.refetch(), isFetching: pages.isFetching },
        }}
        columns={columns}
        data={pages.data ?? []}
        loading={pages.isLoading}
        empty={{ title: t('emptyTitle'), description: t('emptyDescription') }}
        getRowId={(p) => p.id}
      />
      <StatusPageEditorDialog
        open={creating || editing !== null}
        page={editing}
        onClose={() => {
          setCreating(false);
          setEditing(null);
        }}
      />
      <StatusPageHostnameDialog page={domainOf} onClose={() => setDomainOf(null)} />
      <DeleteStatusPageDialog page={deleting} onOpenChange={(isOpen) => !isOpen && setDeleting(null)} />
    </>
  );
}
