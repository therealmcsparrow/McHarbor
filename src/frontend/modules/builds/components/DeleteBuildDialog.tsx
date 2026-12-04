// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useDeleteBuildDefinition, type BuildDefinition } from '../hooks/useBuilds';

type DeleteBuildDialogProps = {
  definition: Pick<BuildDefinition, 'id' | 'name'> | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteBuildDialog({ definition, onOpenChange, onSuccess }: DeleteBuildDialogProps) {
  const { t } = useTranslation('images');
  const remove = useDeleteBuildDefinition();
  return (
    <MutationConfirmDialog
      open={definition !== null}
      onOpenChange={onOpenChange}
      title={t('builds.delete.title', { name: definition?.name ?? '' })}
      description={t('builds.delete.description')}
      confirmLabel={t('actions.delete', { ns: 'common' })}
      variant="destructive"
      permission={PERM.BUILDS_DELETE}
      mutation={remove}
      variables={{ id: definition?.id ?? '' }}
      onSuccess={onSuccess}
    />
  );
}
