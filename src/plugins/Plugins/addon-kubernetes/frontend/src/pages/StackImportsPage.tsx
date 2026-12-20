// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconRocket, IconTrash } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { PageHeader } from '@resources/layout/PageHeader';
import { ClusterSelect } from '../components/ClusterSelect';
import { useApplyStackImport, useRemoveStackImport, useStackImports, type StackImport } from '../hooks/useStackImports';
import { KUBE_PERM } from '../permissions';

type Pending = { item: StackImport; action: 'apply' | 'remove' };

/**
 * Stacks the host's stack importer recorded for the selected cluster. Nothing reaches the cluster
 * until an operator with kubernetes.stacks.manage applies one.
 */
export function StackImportsPage() {
  const { t } = useTranslation('kubernetes');
  const imports = useStackImports();
  const apply = useApplyStackImport();
  const remove = useRemoveStackImport();
  const [pending, setPending] = useState<Pending | null>(null);
  const items = imports.data ?? [];
  const removing = pending?.action === 'remove';

  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-4">
      <PageHeader
        title={t('stackImports.title')}
        description={t('stackImports.description')}
        actions={<ClusterSelect />}
      />
      {imports.isLoading && <Spinner />}
      {imports.error && (
        <ErrorState
          variant="card"
          title={t('stackImports.loadFailed')}
          error={imports.error}
          onRetry={() => void imports.refetch()}
        />
      )}
      {imports.data && items.length === 0 && <p className="text-sm text-muted-foreground">{t('stackImports.empty')}</p>}
      {items.length > 0 && (
        <ul className="divide-y divide-border overflow-y-auto rounded-lg border border-border bg-card">
          {items.map((s) => (
            <li key={s.id} className="flex flex-wrap items-center justify-between gap-3 p-3">
              <div className="min-w-0 space-y-0.5">
                <p className="truncate font-mono text-sm text-foreground">
                  {s.name} · {s.namespace}
                </p>
                <p className="truncate text-xs text-muted-foreground">{s.origin || t('stackImports.noOrigin')}</p>
                <p className="truncate text-xs text-muted-foreground">
                  {t('stackImports.objects', { count: s.objects.length, names: s.objects.join(', ') })}
                </p>
              </div>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  permission={KUBE_PERM.STACKS_MANAGE}
                  aria-label={t('stackImports.applyLabel', { name: s.name })}
                  onClick={() => setPending({ item: s, action: 'apply' })}
                >
                  <IconRocket className="size-4" />
                  {t('stackImports.apply')}
                </Button>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  permission={KUBE_PERM.STACKS_MANAGE}
                  aria-label={t('stackImports.removeLabel', { name: s.name })}
                  onClick={() => setPending({ item: s, action: 'remove' })}
                >
                  <IconTrash className="size-4" />
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(next) => !next && setPending(null)}
        title={t(removing ? 'stackImports.removeTitle' : 'stackImports.applyTitle', {
          name: pending?.item.name ?? '',
          namespace: pending?.item.namespace ?? '',
        })}
        description={t(removing ? 'stackImports.removeDescription' : 'stackImports.applyDescription')}
        confirmLabel={t(removing ? 'stackImports.remove' : 'stackImports.apply')}
        variant={removing ? 'destructive' : 'caution'}
        permission={KUBE_PERM.STACKS_MANAGE}
        loading={apply.isPending || remove.isPending}
        onConfirm={() => {
          if (!pending) return;
          if (removing) remove.mutate(pending.item.id);
          else apply.mutate(pending.item.id);
          setPending(null);
        }}
      />
    </div>
  );
}
