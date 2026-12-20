// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { formatDate } from '@resources/utils/format';
import { useClusterNames, useDataRoot, useSetDataRoot } from '../../hooks/useDeployTemplate';
import { KUBE_PERM } from '../../permissions';
import type { DataRootRequest } from '../../deploy-types';

const ROOT_EXAMPLE = '/srv/mcharbor';

/**
 * Where template volumes live: a folder on one node, or the cluster's default StorageClass.
 * Saving runs a short-lived Pod on the chosen node that writes and reads back a marker file,
 * so the confirm says so; a root that fails the check is never stored.
 */
export function DataRootCard() {
  const { t } = useTranslation('kubernetes');
  const current = useDataRoot();
  const names = useClusterNames();
  const save = useSetDataRoot();
  const rootId = useId();
  const [root, setRoot] = useState('');
  const [node, setNode] = useState('');
  const [pending, setPending] = useState<'save' | 'clear' | null>(null);

  const stored = current.data;
  const variables: DataRootRequest = pending === 'clear' ? { root: '', node: '' } : { root: root.trim(), node };
  const nodes = names.data?.nodes ?? [];

  return (
    <section
      className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4"
      aria-labelledby={`${rootId}-title`}
    >
      <div>
        <h2 id={`${rootId}-title`} className="text-base font-semibold">
          {t('deploy.dataRoot.title')}
        </h2>
        <p className="text-sm text-muted-foreground">{t('deploy.dataRoot.description')}</p>
      </div>
      {current.isLoading && <Spinner />}
      {stored?.set ? (
        <Alert variant="success" title={t('deploy.dataRoot.active', { root: stored.root })}>
          <p className="text-sm">{t('deploy.dataRoot.pinned', { node: stored.node })}</p>
          {stored.validatedAt && (
            <p className="text-xs text-muted-foreground">
              {t('deploy.dataRoot.validated', {
                at: formatDate(stored.validatedAt),
                by: stored.validatedBy || '-',
              })}
            </p>
          )}
        </Alert>
      ) : (
        stored && <Alert variant="info" description={t('deploy.dataRoot.none')} />
      )}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div className="flex flex-col gap-1">
          <Label htmlFor={rootId}>{t('deploy.dataRoot.rootLabel')}</Label>
          <Input
            id={rootId}
            value={root}
            placeholder={ROOT_EXAMPLE}
            autoComplete="off"
            onChange={(evt) => setRoot(evt.target.value)}
          />
          <p className="text-xs text-muted-foreground">{t('deploy.dataRoot.rootHint')}</p>
        </div>
        <div className="flex flex-col gap-1">
          <Label>{t('deploy.dataRoot.nodeLabel')}</Label>
          <Select
            ariaLabel={t('deploy.dataRoot.nodeLabel')}
            value={node}
            onChange={setNode}
            placeholder={t('deploy.dataRoot.nodePlaceholder')}
            options={nodes.map((nodeName) => ({ value: nodeName, label: nodeName }))}
          />
          <p className="text-xs text-muted-foreground">{t('deploy.dataRoot.nodeHint')}</p>
        </div>
      </div>
      <div className="flex justify-end gap-2">
        {stored?.set && (
          <Button variant="outline" permission={KUBE_PERM.DATA_ROOT_MANAGE} onClick={() => setPending('clear')}>
            {t('deploy.dataRoot.clear')}
          </Button>
        )}
        <Button
          permission={KUBE_PERM.DATA_ROOT_MANAGE}
          disabled={!root.trim() || !node}
          onClick={() => setPending('save')}
        >
          {t('deploy.dataRoot.save')}
        </Button>
      </div>
      <MutationConfirmDialog
        open={pending !== null}
        onOpenChange={(next) => !next && setPending(null)}
        title={pending === 'clear' ? t('deploy.dataRoot.confirmClearTitle') : t('deploy.dataRoot.confirmTitle')}
        description={
          pending === 'clear'
            ? t('deploy.dataRoot.confirmClear')
            : t('deploy.dataRoot.confirm', { root: root.trim(), node })
        }
        confirmLabel={pending === 'clear' ? t('deploy.dataRoot.clear') : t('deploy.dataRoot.save')}
        variant="caution"
        permission={KUBE_PERM.DATA_ROOT_MANAGE}
        mutation={save}
        variables={variables}
        onSuccess={() => {
          setPending(null);
          setRoot('');
        }}
      />
    </section>
  );
}
