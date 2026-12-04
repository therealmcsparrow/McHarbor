// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus, IconServerCog } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { TablePage } from '@resources/layout/TablePage';
import { PERM } from '@core/auth/permissionKeys';
import { useBuildDefinitions, useRunBuild, type BuildDefinition } from '../hooks/useBuilds';
import { useBuildColumns } from '../hooks/useBuildColumns';
import { BuildEditorDialog } from '../components/BuildEditorDialog';
import { BuildHistoryDialog } from '../components/BuildHistoryDialog';
import { BuildWebhookDialog } from '../components/BuildWebhookDialog';
import { BuildersDialog } from '../components/BuildersDialog';
import { DeleteBuildDialog } from '../components/DeleteBuildDialog';

export default function BuildsPage() {
  const { t } = useTranslation('images');
  const definitions = useBuildDefinitions();
  const run = useRunBuild();
  const [editing, setEditing] = useState<BuildDefinition | null>(null);
  const [creating, setCreating] = useState(false);
  const [historyFor, setHistory] = useState<BuildDefinition | null>(null);
  const [webhook, setWebhook] = useState<BuildDefinition | null>(null);
  const [deleting, setDeleting] = useState<BuildDefinition | null>(null);
  const [buildersOpen, setBuildersOpen] = useState(false);

  const columns = useBuildColumns({
    onRun: (d) => run.mutate(d.id, { onSuccess: () => setHistory(d) }),
    onHistory: setHistory,
    onWebhook: setWebhook,
    onEdit: setEditing,
    onDelete: setDeleting,
    running: run.isPending,
  });

  if (definitions.isError) {
    return <ErrorState error={definitions.error} onRetry={() => void definitions.refetch()} />;
  }

  return (
    <>
      <TablePage
        id="builds"
        title={t('builds.title')}
        description={t('builds.description')}
        actions={
          <>
            <Button variant="outline" onClick={() => setBuildersOpen(true)}>
              <IconServerCog className="size-4" aria-hidden="true" />
              {t('builds.builders.open')}
            </Button>
            <Button permission={PERM.BUILDS_MANAGE} onClick={() => setCreating(true)}>
              <IconPlus className="size-4" aria-hidden="true" />
              {t('builds.create')}
            </Button>
          </>
        }
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void definitions.refetch(), isFetching: definitions.isFetching },
        }}
        columns={columns}
        data={definitions.data ?? []}
        loading={definitions.isLoading}
        empty={{ title: t('builds.emptyTitle'), description: t('builds.emptyDescription') }}
        getRowId={(d) => d.id}
      />
      <BuildEditorDialog
        open={creating || editing !== null}
        definition={editing}
        onClose={() => {
          setCreating(false);
          setEditing(null);
        }}
      />
      <BuildHistoryDialog definition={historyFor} onClose={() => setHistory(null)} />
      <BuildWebhookDialog definition={webhook} onClose={() => setWebhook(null)} />
      <BuildersDialog open={buildersOpen} onClose={() => setBuildersOpen(false)} />
      <DeleteBuildDialog definition={deleting} onOpenChange={(isOpen) => !isOpen && setDeleting(null)} />
    </>
  );
}
