// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useDeleteFolder } from '../hooks/useSecretFolders';

type DeleteFolderDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  path: string | null;
  onSuccess?: () => void;
};

/** Deletes an empty folder and its grants. The server refuses a folder that still holds anything,
 *  and that refusal is shown in the dialog, which stays open. */
export function DeleteFolderDialog({ open: isOpen, onOpenChange, path, onSuccess }: DeleteFolderDialogProps) {
  const { t } = useTranslation('secrets');
  const deleteFolder = useDeleteFolder();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('folders.delete.title')}
      description={t('folders.delete.description', { path: path ?? '' })}
      confirmLabel={t('folders.delete.confirm')}
      permission={PERM.SECRETS_MANAGE}
      mutation={deleteFolder}
      variables={path ?? ''}
      disabled={!path}
      onSuccess={() => onSuccess?.()}
    />
  );
}
