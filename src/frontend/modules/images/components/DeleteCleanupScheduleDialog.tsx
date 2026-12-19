// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useDeleteImageCleanupSchedule } from '@resources/hooks/useImageCleanup';
import { PERM } from '@core/auth/permissionKeys';

type DeleteCleanupScheduleDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteCleanupScheduleDialog({
  open: isOpen,
  onOpenChange,
  onSuccess,
}: DeleteCleanupScheduleDialogProps) {
  const { t } = useTranslation('images');
  const deleteSchedule = useDeleteImageCleanupSchedule();

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('cleanup.delete.title')}
      description={t('cleanup.delete.description')}
      confirmLabel={t('cleanup.delete.confirm')}
      permission={PERM.IMAGES_MANAGE}
      mutation={deleteSchedule}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}
