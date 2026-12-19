// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { REVEAL_KEYS, useCancelRevealRequest } from '../hooks/useSecretPolicy';

type CancelRevealRequestDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  secretId: string;
  secretName: string;
  approvalId: string;
  onSuccess?: () => void;
};

/** Withdraws the caller's own reveal request; nobody can approve it afterwards. */
export function CancelRevealRequestDialog({
  open: isOpen,
  onOpenChange,
  secretId,
  secretName,
  approvalId,
  onSuccess,
}: CancelRevealRequestDialogProps) {
  const { t } = useTranslation('secrets');
  const cancel = useCancelRevealRequest();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('policy.request.cancelTitle', { name: secretName })}
      description={t('policy.request.cancelBody')}
      confirmLabel={t('policy.request.cancel')}
      permission={REVEAL_KEYS}
      mutation={cancel}
      variables={{ id: secretId, approvalId }}
      onSuccess={onSuccess}
    />
  );
}
