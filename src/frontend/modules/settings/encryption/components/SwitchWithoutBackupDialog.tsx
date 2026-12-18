// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useSwitchKeyRing } from '../hooks/useEncryption';

type SwitchWithoutBackupDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

const NO_BACKUP = { withBackup: false } as const;

export function SwitchWithoutBackupDialog({ open: isOpen, onOpenChange, onSuccess }: SwitchWithoutBackupDialogProps) {
  const { t } = useTranslation('encryption');
  const switchRing = useSwitchKeyRing();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('switch.noBackupTitle')}
      description={t('switch.noBackupDescription')}
      confirmLabel={t('switch.noBackupConfirm')}
      variant="destructive"
      permission={PERM.ENCRYPTION_ROTATE}
      mutation={switchRing}
      variables={NO_BACKUP}
      onSuccess={onSuccess}
    />
  );
}
