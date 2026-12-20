// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useCancelDeploy } from '@resources/hooks/useStacks';

type CancelDeployDialogProps = {
  open: boolean;
  stackName: string;
  deployId: string;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/** Confirms stopping a running deploy; the key that starts a deploy is the one that stops it. */
export function CancelDeployDialog({
  open: isOpen,
  stackName,
  deployId,
  onOpenChange,
  onSuccess,
}: CancelDeployDialogProps) {
  const { t } = useTranslation('stacks');
  const cancel = useCancelDeploy();

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('deployOutput.confirmTitle')}
      description={t('deployOutput.confirmBody', { name: stackName })}
      confirmLabel={t('deployOutput.confirmAction')}
      permission={PERM.STACKS_MANAGE}
      mutation={cancel}
      variables={{ stackName, deployId }}
      onSuccess={onSuccess}
    />
  );
}
