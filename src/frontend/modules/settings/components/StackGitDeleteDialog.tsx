// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useDeleteStackGitBackupPlan, type StackGitBackupPlan } from '../hooks/useStackGitBackup';

type StackGitDeleteDialogProps = {
  plan: StackGitBackupPlan | null;
  onOpenChange: (open: boolean) => void;
};

/** StackGitDeleteDialog removes a plan and its run history; commits already in the repository stay. */
export function StackGitDeleteDialog({ plan, onOpenChange }: StackGitDeleteDialogProps) {
  const { t } = useTranslation('configsync');
  const remove = useDeleteStackGitBackupPlan();
  return (
    <MutationConfirmDialog
      open={plan !== null}
      onOpenChange={onOpenChange}
      title={t('stackGit.delete.title')}
      description={t('stackGit.delete.description', { name: plan?.name ?? '' })}
      confirmLabel={t('stackGit.delete.confirm')}
      permission={PERM.BACKUPS_DELETE}
      permissionEnvironmentId={plan?.environmentId}
      mutation={remove}
      variables={plan?.id ?? ''}
    />
  );
}
