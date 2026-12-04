// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useRemoveConfigGitSource } from '../hooks/useConfigGitSource';

type ConfigGitRemoveDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/** ConfigGitRemoveDialog stops reading configuration from Git; what was applied stays. */
export function ConfigGitRemoveDialog({ open: isOpen, onOpenChange, onSuccess }: ConfigGitRemoveDialogProps) {
  const { t } = useTranslation('configsync');
  const remove = useRemoveConfigGitSource();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('git.removeTitle')}
      description={t('git.removeDescription')}
      confirmLabel={t('git.remove')}
      variant="destructive"
      permission={PERM.CONFIG_SYNC_MANAGE}
      mutation={remove}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}
