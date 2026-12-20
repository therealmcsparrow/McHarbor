// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useDeployTemplate } from '../../hooks/useDeployTemplate';
import { KUBE_PERM } from '../../permissions';
import type { TemplateResult, TemplateSpec } from '../../deploy-types';

type Props = {
  spec: TemplateSpec;
  preview: TemplateResult;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/** Shows the generated manifest and where the data will live, then creates it on confirm. */
export function DeployConfirmDialog({ spec, preview, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('kubernetes');
  const deploy = useDeployTemplate();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('deploy.template.confirmTitle', { name: spec.name, namespace: spec.namespace })}
      description={t('deploy.template.confirmDescription')}
      confirmLabel={t('deploy.template.deploy')}
      variant={preview.storage === 'dataRoot' ? 'caution' : 'default'}
      permission={KUBE_PERM.DEPLOY}
      mutation={deploy}
      variables={spec}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-3 text-sm">
        {preview.storage === 'dataRoot' ? (
          <Alert
            variant="warning"
            title={t('deploy.template.storageRoot', { path: preview.dataPath, node: preview.node })}
            description={t('deploy.template.storageRootHint')}
          />
        ) : (
          <Alert variant="info" description={t('deploy.template.storageDefault')} />
        )}
        <div className="flex flex-col gap-1">
          <p className="font-medium">{t('deploy.template.objects')}</p>
          <ul className="rounded-md border border-border bg-muted p-2 font-mono text-xs">
            {preview.objects.map((ref) => (
              <li key={ref}>{ref}</li>
            ))}
          </ul>
        </div>
        <div className="flex flex-col gap-1">
          <p className="font-medium">{t('deploy.template.manifest')}</p>
          <pre className="max-h-72 overflow-auto rounded-md border border-border bg-muted p-2 font-mono text-xs">
            {preview.manifest}
          </pre>
        </div>
      </div>
    </MutationConfirmDialog>
  );
}
