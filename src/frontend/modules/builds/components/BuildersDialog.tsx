// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useBuilders, usePruneBuildCache, useSetBuilder } from '../hooks/useBuilds';

type BuildersDialogProps = { open: boolean; onClose: () => void };

export function BuildersDialog({ open: isOpen, onClose }: BuildersDialogProps) {
  const { t } = useTranslation('images');
  const environments = useEnvironmentStore((s) => s.environments);
  const builders = useBuilders();
  const setBuilder = useSetBuilder();
  const prune = usePruneBuildCache();
  const canManage = usePermission(PERM.BUILDS_MANAGE);
  const [pruning, setPruning] = useState<string | null>(null);
  const flagged = new Set((builders.data ?? []).map((b) => b.environmentId));

  return (
    <>
      <Dialog open={isOpen} onOpenChange={(next) => !next && onClose()}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t('builds.builders.title')}</DialogTitle>
            <DialogDescription>{t('builds.builders.description')}</DialogDescription>
          </DialogHeader>
          <DialogBody>
            {builders.isError ? (
              <ErrorState error={builders.error} onRetry={() => void builders.refetch()} />
            ) : (
              <ul className="divide-y divide-border">
                {environments.map((env) => (
                  <li key={env.id} className="flex items-center gap-3 py-2">
                    <Switch
                      checked={flagged.has(env.id)}
                      disabled={!canManage || setBuilder.isPending}
                      aria-label={t('builds.builders.toggle', { name: env.name })}
                      onCheckedChange={(checked) => setBuilder.mutate({ envId: env.id, flagged: checked })}
                    />
                    <span className="min-w-0 flex-1 truncate text-sm text-foreground">{env.name}</span>
                    {flagged.has(env.id) && (
                      <Button
                        variant="outline"
                        size="sm"
                        permission={PERM.BUILDS_DELETE}
                        onClick={() => setPruning(env.id)}
                      >
                        {t('builds.builders.prune')}
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </DialogBody>
        </DialogContent>
      </Dialog>
      <MutationConfirmDialog
        open={pruning !== null}
        onOpenChange={(next) => setPruning(next ? pruning : null)}
        title={t('builds.builders.pruneTitle')}
        description={t('builds.builders.pruneDescription')}
        confirmLabel={t('builds.builders.prune')}
        permission={PERM.BUILDS_DELETE}
        mutation={prune}
        variables={pruning ?? ''}
      />
    </>
  );
}
