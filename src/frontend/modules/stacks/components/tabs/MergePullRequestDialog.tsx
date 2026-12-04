// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useMergeStackPullRequest } from '../../hooks/useStackGitSource';

type MergePullRequestDialogProps = {
  stackName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function MergePullRequestDialog({
  stackName,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: MergePullRequestDialogProps) {
  const { t } = useTranslation('gitops');
  const merge = useMergeStackPullRequest(stackName);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('writeback.mergeTitle')}
      description={t('writeback.mergeDescription')}
      confirmLabel={t('writeback.mergePullRequest')}
      variant="destructive"
      permission={PERM.GITOPS_APPROVE}
      mutation={merge}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}
