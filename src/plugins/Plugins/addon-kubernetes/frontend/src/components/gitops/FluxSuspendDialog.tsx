// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useFluxSuspend } from '../../hooks/useGitOps';
import { KUBE_PERM } from '../../permissions';
import type { FluxRef } from '../../gitops-types';

type Props = {
  target: FluxRef;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/** Suspending stops Flux correcting drift as well as applying Git, so it asks first. */
export function FluxSuspendDialog({ target, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('kubernetes');
  const suspend = useFluxSuspend();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('gitops.suspend.title', { name: target.name })}
      description={t('gitops.suspend.description', { namespace: target.namespace, name: target.name })}
      confirmLabel={t('gitops.suspend.confirm')}
      variant="caution"
      permission={KUBE_PERM.GITOPS_MANAGE}
      mutation={suspend}
      variables={target}
      onSuccess={onSuccess}
    />
  );
}
