// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useAdoptAsStack, type AdoptStackResult } from '../hooks/useComposeConvert';

type AdoptStackDialogProps = {
  containerIds: string[];
  stackName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (result: AdoptStackResult) => void;
};

/** Both keys gate the route and a button takes "any of", so the first one missing is the one named. */
function useAdoptPermission(): string {
  const canStacks = usePermission(PERM.STACKS_MANAGE);
  const canContainers = usePermission(PERM.CONTAINERS_MANAGE);
  if (!canStacks) return PERM.STACKS_MANAGE;
  if (!canContainers) return PERM.CONTAINERS_MANAGE;
  return PERM.STACKS_MANAGE;
}

export function AdoptStackDialog({
  containerIds,
  stackName,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: AdoptStackDialogProps) {
  const { t } = useTranslation('containers');
  const adopt = useAdoptAsStack();
  const permission = useAdoptPermission();

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('composeConvert.adopt.title')}
      description={t('composeConvert.adopt.description', { name: stackName, count: containerIds.length })}
      confirmLabel={t('composeConvert.adopt.confirm')}
      permission={permission}
      mutation={adopt}
      variables={{ containerIds, stackName, dryRun: false }}
      onSuccess={onSuccess}
    />
  );
}
