// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Switch } from '@resources/components/ui/Switch';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { PERM } from '@core/auth/permissionKeys';
import { useContainerUpdateRunner, useSetContainerUpdateRunner } from '../hooks/useContainerUpdateRunner';

// The master switch is off on every install until an operator turns it on, so
// policies saved before the runner existed never act on their own after an upgrade.
export function ContainerUpdateRunnerSwitch() {
  const { t } = useTranslation('settings');
  const runner = useContainerUpdateRunner();
  const save = useSetContainerUpdateRunner();
  const gate = usePermissionGate(PERM.UPDATES_MANAGE);
  const enabled = runner.data?.enabled ?? false;
  const detached = runner.data !== undefined && !runner.data.attached;

  return (
    <div className="mc-glass flex items-start justify-between gap-4 rounded-lg p-4">
      <div className="space-y-1">
        <p id="container-update-runner-label" className="text-sm font-medium text-foreground">
          {t('updates.runner.label')}
        </p>
        <p className="text-xs text-muted-foreground">
          {enabled ? t('updates.runner.onHint') : t('updates.runner.offHint')}
        </p>
        {detached && <p className="text-xs text-destructive">{t('updates.runner.detached')}</p>}
        {gate.denied && <p className="text-xs text-muted-foreground">{gate.reason}</p>}
      </div>
      <Switch
        aria-labelledby="container-update-runner-label"
        checked={enabled}
        disabled={runner.isLoading || save.isPending || gate.denied}
        onCheckedChange={(v) => save.mutate(v)}
      />
    </div>
  );
}
