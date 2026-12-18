// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useDeleteVolumeFile } from '../hooks/useVolumeFiles';
import { RunningContainersWarning } from './RunningContainersWarning';

type DeleteVolumeFileDialogProps = {
  volumeName: string;
  /** Path inside the volume; null keeps the dialog closed. */
  path: string | null;
  runningContainers: string[];
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteVolumeFileDialog({
  volumeName,
  path,
  runningContainers,
  onOpenChange,
  onSuccess,
}: DeleteVolumeFileDialogProps) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const deleteFile = useDeleteVolumeFile(volumeName);
  const fileName = path?.split('/').pop() ?? '';

  return (
    <MutationConfirmDialog
      open={path !== null}
      onOpenChange={onOpenChange}
      title={t('files.deleteTitle', { name: fileName })}
      description={t('files.deleteDescription', { path: path ?? '' })}
      confirmLabel={t('actions.delete', { ns: 'common' })}
      permission={PERM.VOLUMES_WRITE}
      permissionEnvironmentId={envId || undefined}
      mutation={deleteFile}
      variables={path ?? ''}
      onSuccess={onSuccess}
    >
      <RunningContainersWarning names={runningContainers} />
    </MutationConfirmDialog>
  );
}
