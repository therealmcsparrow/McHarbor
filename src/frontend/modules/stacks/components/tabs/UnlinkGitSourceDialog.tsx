// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useDeleteStackGitSource } from '../../hooks/useStackGitSource';

type UnlinkGitSourceDialogProps = {
  stackName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function UnlinkGitSourceDialog({
  stackName,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: UnlinkGitSourceDialogProps) {
  const { t } = useTranslation('gitops');
  const unlink = useDeleteStackGitSource(stackName);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('writeback.unlinkTitle')}
      description={t('writeback.unlinkDescription')}
      confirmLabel={t('writeback.unlink')}
      variant="destructive"
      permission={PERM.GITOPS_MANAGE}
      mutation={unlink}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}
