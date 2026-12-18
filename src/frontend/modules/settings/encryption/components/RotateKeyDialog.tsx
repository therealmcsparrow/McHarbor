// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useRotateKey } from '../hooks/useEncryption';

type RotateKeyDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RotateKeyDialog({ open: isOpen, onOpenChange, onSuccess }: RotateKeyDialogProps) {
  const { t } = useTranslation('encryption');
  const rotate = useRotateKey();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('rotate.title')}
      description={t('rotate.description')}
      confirmLabel={t('rotate.confirm')}
      variant="destructive"
      permission={PERM.ENCRYPTION_ROTATE}
      mutation={rotate}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}
