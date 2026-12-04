// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useExitMaintenance, useRunDrain, type DrainReport } from '@resources/hooks/useMaintenance';

type MaintenanceActionDialogProps = {
  envId: string;
  envName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

type MaintenanceExitDialogProps = Omit<MaintenanceActionDialogProps, 'onSuccess'> & {
  onSuccess?: (restoreReport: DrainReport | null) => void;
};

/** Ends maintenance, which resumes the environment's alerts, auto-heal and update policies. */
export function MaintenanceExitDialog({
  envId,
  envName,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: MaintenanceExitDialogProps) {
  const { t } = useTranslation('environments');
  const mutation = useExitMaintenance(envId);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('maintenance.exit.title', { name: envName })}
      description={t('maintenance.exit.description')}
      confirmLabel={t('maintenance.exit.confirm')}
      variant="caution"
      permission={PERM.ENVIRONMENTS_MAINTENANCE}
      mutation={mutation}
      variables={undefined}
      onSuccess={(result) => onSuccess?.(result?.restoreReport ?? null)}
    />
  );
}

/** Runs the drain again for an environment already in maintenance. */
export function MaintenanceDrainDialog({
  envId,
  envName,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: MaintenanceActionDialogProps) {
  const { t } = useTranslation('environments');
  const mutation = useRunDrain(envId);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('maintenance.drain.title', { name: envName })}
      description={t('maintenance.drain.description')}
      confirmLabel={t('maintenance.drain.confirm')}
      variant="destructive"
      permission={PERM.ENVIRONMENTS_MAINTENANCE}
      mutation={mutation}
      variables={undefined}
      onSuccess={() => onSuccess?.()}
    />
  );
}
