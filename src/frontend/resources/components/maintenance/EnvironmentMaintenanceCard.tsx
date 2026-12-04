// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { useLocaleFormat } from '@resources/hooks/useLocaleFormat';
import { useMaintenanceState, type DrainReport } from '@resources/hooks/useMaintenance';
import { formatDate } from '@resources/utils/format';
import { MaintenanceDrainReport } from './MaintenanceDrainReport';
import { MaintenanceEnterDialog } from './MaintenanceEnterDialog';
import { MaintenanceDrainDialog, MaintenanceExitDialog } from './MaintenanceExitDialogs';
import { MaintenanceWindows } from './MaintenanceWindows';

type EnvironmentMaintenanceCardProps = { envId: string; envName: string };

/** One environment's maintenance switch, the drain it ran and its scheduled windows. */
export function EnvironmentMaintenanceCard({ envId, envName }: EnvironmentMaintenanceCardProps) {
  const { t } = useTranslation('environments');
  const formatPrefs = useLocaleFormat();
  const state = useMaintenanceState(envId);
  const [dialog, setDialog] = useState<'enter' | 'exit' | 'drain' | null>(null);
  const onDialogOpenChange = (isOpen: boolean) => {
    if (!isOpen) setDialog(null);
  };
  // The restore report comes back only in the exit response, and useMaintenanceState is empty
  // once maintenance ends, so the card keeps it.
  const [restoreReport, setRestoreReport] = useState<DrainReport | null>(null);
  const current = state.data ?? null;

  if (state.isError) {
    return <ErrorState error={state.error} onRetry={() => void state.refetch()} />;
  }

  return (
    <div className="mc-glass space-y-4 rounded-lg p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h3 className="text-sm font-medium text-foreground">{t('maintenance.title')}</h3>
            {state.isPending ? (
              <Spinner className="size-4" />
            ) : (
              <Badge variant={current ? 'warning' : 'secondary'}>
                {current ? t('maintenance.status.on') : t('maintenance.status.off')}
              </Badge>
            )}
          </div>
          <p className="mt-0.5 text-xs text-muted-foreground">{t('maintenance.description')}</p>
        </div>
        <div className="flex items-center gap-2">
          {current ? (
            <>
              <Button
                size="sm"
                variant="outline"
                permission={PERM.ENVIRONMENTS_MAINTENANCE}
                onClick={() => setDialog('drain')}
              >
                {t('maintenance.drain.run')}
              </Button>
              <Button size="sm" permission={PERM.ENVIRONMENTS_MAINTENANCE} onClick={() => setDialog('exit')}>
                {t('maintenance.exit.confirm')}
              </Button>
            </>
          ) : (
            <Button
              size="sm"
              permission={PERM.ENVIRONMENTS_MAINTENANCE}
              disabled={state.isPending}
              onClick={() => setDialog('enter')}
            >
              {t('maintenance.enter.confirm')}
            </Button>
          )}
        </div>
      </div>

      {current && (
        <Alert variant="warning" title={current.reason || t('maintenance.noReason')}>
          <p className="text-xs text-muted-foreground">
            {t('maintenance.startedBy', { user: current.startedBy, when: formatDate(current.startedAt, formatPrefs) })}
            {current.until ? ` ${t('maintenance.banner.until', { when: formatDate(current.until, formatPrefs) })}` : ''}
            {current.source === 'schedule' ? ` ${t('maintenance.fromWindow')}` : ''}
          </p>
        </Alert>
      )}
      {current?.drainReport && <MaintenanceDrainReport report={current.drainReport} />}
      {!current && restoreReport && <MaintenanceDrainReport report={restoreReport} restore />}

      <MaintenanceWindows envId={envId} />

      <MaintenanceEnterDialog
        envId={envId}
        envName={envName}
        open={dialog === 'enter'}
        onOpenChange={(isOpen) => {
          if (isOpen) setRestoreReport(null);
          onDialogOpenChange(isOpen);
        }}
      />
      <MaintenanceExitDialog
        envId={envId}
        envName={envName}
        open={dialog === 'exit'}
        onOpenChange={onDialogOpenChange}
        onSuccess={setRestoreReport}
      />
      <MaintenanceDrainDialog
        envId={envId}
        envName={envName}
        open={dialog === 'drain'}
        onOpenChange={onDialogOpenChange}
      />
    </div>
  );
}
