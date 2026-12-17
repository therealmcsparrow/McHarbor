// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useDeleteScanDigest, type ScanDigest } from '../hooks/useScanDigests';

type DeleteScanDigestDialogProps = {
  digest: Pick<ScanDigest, 'id' | 'name'> | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteScanDigestDialog({ digest, onOpenChange, onSuccess }: DeleteScanDigestDialogProps) {
  const { t } = useTranslation('security');
  const remove = useDeleteScanDigest();
  return (
    <MutationConfirmDialog
      open={digest !== null}
      onOpenChange={onOpenChange}
      title={t('scanDigests.delete.title', { name: digest?.name ?? '' })}
      description={t('scanDigests.delete.description')}
      confirmLabel={t('scanDigests.action.delete')}
      variant="destructive"
      permission={PERM.SCANS_DIGESTS_MANAGE}
      mutation={remove}
      variables={{ id: digest?.id ?? '' }}
      onSuccess={onSuccess}
    />
  );
}
