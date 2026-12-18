// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useArgoSync } from '../../hooks/useGitOps';
import { KUBE_PERM } from '../../permissions';
import type { ArgoRef, ArgoSettings, SyncVia } from '../../gitops-types';

type Props = {
  target: ArgoRef;
  settings: ArgoSettings | undefined;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
  /** Opens with prune already ticked, as when the drawer offers to prune listed extras. */
  initialPrune?: boolean;
  /** More than one source: each syncs at its own target revision, so no single revision is offered. */
  sourceCount?: number;
};

/**
 * Confirms an Argo CD sync and lets the operator choose how it runs. The two paths are
 * not equivalent: through Argo CD's API its RBAC, sync windows and source checks apply;
 * through the Kubernetes API only McHarbor's permissions do, and the dialog says so.
 */
export function ArgoSyncDialog({
  target,
  settings,
  open: isOpen,
  onOpenChange,
  onSuccess,
  initialPrune = false,
  sourceCount = 1,
}: Props) {
  const { t } = useTranslation('kubernetes');
  const sync = useArgoSync();
  const deleteGate = usePermissionGate(KUBE_PERM.DELETE);
  const hasToken = Boolean(settings?.hasToken);
  const [chosenVia, setChosenVia] = useState<SyncVia | null>(null);
  const [revision, setRevision] = useState('');
  const [prune, setPrune] = useState(initialPrune);

  const via: SyncVia = hasToken ? (chosenVia ?? settings?.defaultSyncVia ?? 'kubernetes') : 'kubernetes';
  const effectivePrune = prune && !deleteGate.denied;
  const revisionId = `argo-sync-revision-${target.namespace}-${target.name}`;
  const pruneId = `argo-sync-prune-${target.namespace}-${target.name}`;

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('gitops.sync.title', { name: target.name })}
      description={t('gitops.sync.description', { namespace: target.namespace, name: target.name })}
      confirmLabel={t('gitops.sync.confirm')}
      variant={effectivePrune ? 'destructive' : 'caution'}
      permission={KUBE_PERM.GITOPS_MANAGE}
      mutation={sync}
      variables={{ ...target, via, revision: sourceCount > 1 ? '' : revision.trim(), prune: effectivePrune }}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-2">
          <Label>{t('gitops.sync.via')}</Label>
          {hasToken ? (
            <Select
              ariaLabel={t('gitops.sync.via')}
              value={via}
              onChange={(value) => setChosenVia(value === 'argocd' ? 'argocd' : 'kubernetes')}
              searchable={false}
              options={[
                { value: 'argocd', label: t('gitops.sync.viaArgocd') },
                { value: 'kubernetes', label: t('gitops.sync.viaKubernetes') },
              ]}
            />
          ) : (
            <p className="text-sm text-muted-foreground">{t('gitops.sync.noToken')}</p>
          )}
          <p className={via === 'kubernetes' ? 'text-sm text-warning' : 'text-sm text-muted-foreground'}>
            {via === 'kubernetes' ? t('gitops.sync.viaKubernetesHint') : t('gitops.sync.viaArgocdHint')}
          </p>
        </div>

        {sourceCount > 1 ? (
          <p className="text-sm text-muted-foreground">{t('gitops.sync.multiSourceHint')}</p>
        ) : (
          <div className="flex flex-col gap-2">
            <Label htmlFor={revisionId}>{t('gitops.sync.revision')}</Label>
            <Input
              id={revisionId}
              value={revision}
              placeholder={t('gitops.sync.revisionPlaceholder')}
              onChange={(evt) => setRevision(evt.target.value)}
            />
            <p className="text-xs text-muted-foreground">{t('gitops.sync.revisionHint')}</p>
          </div>
        )}

        <div className="flex flex-col gap-1">
          <div className="flex items-center justify-between gap-3">
            <Label htmlFor={pruneId}>{t('gitops.sync.prune')}</Label>
            <Switch id={pruneId} checked={effectivePrune} disabled={deleteGate.denied} onCheckedChange={setPrune} />
          </div>
          <p className="text-xs text-muted-foreground">{t('gitops.sync.pruneHint')}</p>
          {deleteGate.denied && <p className="text-xs text-muted-foreground">{deleteGate.reason}</p>}
        </div>
      </div>
    </MutationConfirmDialog>
  );
}
