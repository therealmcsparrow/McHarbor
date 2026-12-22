// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useStopOnBehalf } from '../hooks/useOnBehalfKeys';

type StopOnBehalfDialogProps = {
  userId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/** Confirms stopping on-behalf approval keys, which revokes every such key the principal holds. */
export function StopOnBehalfDialog({ userId, open: isOpen, onOpenChange, onSuccess }: StopOnBehalfDialogProps) {
  const { t } = useTranslation('security');
  const stopKeys = useStopOnBehalf(userId);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('onBehalf.stopTitle')}
      description={t('onBehalf.stopConfirm')}
      permission={PERM.USERS_MANAGE}
      mutation={stopKeys}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}
