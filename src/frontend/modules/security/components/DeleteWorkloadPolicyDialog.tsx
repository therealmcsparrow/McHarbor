// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useDeleteWorkloadPolicy } from '../hooks/useWorkloadPolicies';

type DeleteWorkloadPolicyDialogProps = {
  policyId: string | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteWorkloadPolicyDialog({ policyId, onOpenChange, onSuccess }: DeleteWorkloadPolicyDialogProps) {
  const { t } = useTranslation('security');
  const deletePolicy = useDeleteWorkloadPolicy();

  return (
    <MutationConfirmDialog
      open={policyId !== null}
      onOpenChange={onOpenChange}
      title={t('workloadIdentity.deletePolicy')}
      description={t('workloadIdentity.deletePolicyConfirm')}
      permission={PERM.API_KEYS_WORKLOAD_MANAGE}
      mutation={deletePolicy}
      variables={policyId ?? ''}
      onSuccess={onSuccess}
    />
  );
}
