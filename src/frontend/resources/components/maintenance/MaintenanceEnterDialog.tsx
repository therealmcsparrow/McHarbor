// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { PERM } from '@core/auth/permissionKeys';
import { useEnterMaintenance, type EnterMaintenanceInput } from '@resources/hooks/useMaintenance';
import { MaintenanceDrainPlan } from './MaintenanceDrainPlan';

type MaintenanceEnterDialogProps = {
  envId: string;
  envName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

// datetime-local carries no zone, so `new Date` reads it as the browser's wall clock; the
// backend's parseUntil wants RFC 3339 and refuses an end time in the past.
function untilToISO(local: string): string | undefined {
  if (!local) return undefined;
  const parsed = new Date(local);
  return Number.isNaN(parsed.getTime()) ? undefined : parsed.toISOString();
}

export function MaintenanceEnterDialog(props: MaintenanceEnterDialogProps) {
  return props.open ? <MaintenanceEnterForm {...props} /> : null;
}

function MaintenanceEnterForm({ envId, envName, onOpenChange, onSuccess }: MaintenanceEnterDialogProps) {
  const { t } = useTranslation('environments');
  const baseId = useId();
  const mutation = useEnterMaintenance(envId);
  const [reason, setReason] = useState('');
  const [until, setUntil] = useState('');
  const [untilInvalid, setUntilInvalid] = useState(false);
  const [drain, setDrain] = useState(false);

  const untilISO = untilToISO(until);
  const variables: EnterMaintenanceInput = { reason: reason.trim(), drain, ...(untilISO ? { until: untilISO } : {}) };

  function changeUntil(value: string) {
    setUntil(value);
    setUntilInvalid(value !== '' && (untilToISO(value) === undefined || new Date(value).getTime() <= Date.now()));
  }

  return (
    <MutationConfirmDialog
      open
      onOpenChange={onOpenChange}
      title={t('maintenance.enter.title', { name: envName })}
      description={t('maintenance.enter.description')}
      confirmLabel={t('maintenance.enter.confirm')}
      variant={drain ? 'destructive' : 'caution'}
      permission={PERM.ENVIRONMENTS_MAINTENANCE}
      mutation={mutation}
      variables={variables}
      disabled={untilInvalid}
      onSuccess={() => onSuccess?.()}
    >
      <div className="space-y-3">
        <div className="space-y-1">
          <Label htmlFor={`${baseId}-reason`}>{t('maintenance.field.reason')}</Label>
          <Input
            id={`${baseId}-reason`}
            value={reason}
            maxLength={500}
            placeholder={t('maintenance.field.reasonPlaceholder')}
            onChange={(evt) => setReason(evt.target.value)}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor={`${baseId}-until`}>{t('maintenance.field.until')}</Label>
          <Input
            id={`${baseId}-until`}
            type="datetime-local"
            value={until}
            aria-invalid={untilInvalid}
            onChange={(evt) => changeUntil(evt.target.value)}
          />
          <p className="text-xs text-muted-foreground">
            {untilInvalid ? t('maintenance.field.untilInvalid') : t('maintenance.field.untilHint')}
          </p>
        </div>
        <div className="flex items-start justify-between gap-3">
          <div className="space-y-0.5">
            <Label htmlFor={`${baseId}-drain`}>{t('maintenance.field.drain')}</Label>
            <p className="text-xs text-muted-foreground">{t('maintenance.field.drainHint')}</p>
          </div>
          <Switch id={`${baseId}-drain`} checked={drain} onCheckedChange={setDrain} />
        </div>
        {drain && <MaintenanceDrainPlan envId={envId} />}
      </div>
    </MutationConfirmDialog>
  );
}
