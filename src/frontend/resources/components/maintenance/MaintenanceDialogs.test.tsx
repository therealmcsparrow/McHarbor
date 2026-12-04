// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describeDestructiveDialog } from '../../../test/destructive';
import { MaintenanceEnterDialog } from './MaintenanceEnterDialog';
import { MaintenanceDrainDialog, MaintenanceExitDialog } from './MaintenanceExitDialogs';
import { DeleteWindowDialog } from './MaintenanceWindows';

const KEY = 'environments.maintenance';

type RenderProps = { onOpenChange: (open: boolean) => void; onSuccess: () => void };

describeDestructiveDialog({
  name: 'MaintenanceEnterDialog',
  method: 'put',
  path: '*/api/maintenance/env-1',
  permission: KEY,
  confirmLabel: 'Start maintenance',
  body: { reason: '', drain: false },
  render: ({ onOpenChange, onSuccess }: RenderProps) => (
    <MaintenanceEnterDialog envId="env-1" envName="prod" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'MaintenanceExitDialog',
  method: 'delete',
  path: '*/api/maintenance/env-1',
  permission: KEY,
  confirmLabel: 'End maintenance',
  render: ({ onOpenChange, onSuccess }: RenderProps) => (
    <MaintenanceExitDialog envId="env-1" envName="prod" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'MaintenanceDrainDialog',
  method: 'post',
  path: '*/api/maintenance/env-1/drain',
  permission: KEY,
  confirmLabel: 'Run drain',
  body: {},
  render: ({ onOpenChange, onSuccess }: RenderProps) => (
    <MaintenanceDrainDialog envId="env-1" envName="prod" open onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describeDestructiveDialog({
  name: 'DeleteWindowDialog',
  method: 'delete',
  path: '*/api/maintenance/env-1/windows/w1',
  permission: KEY,
  confirmLabel: 'Delete window',
  reportsSuccess: false,
  render: ({ onOpenChange }: RenderProps) => (
    <DeleteWindowDialog
      envId="env-1"
      target={{
        id: 'w1',
        name: 'weekly',
        cron: '0 3 * * 0',
        durationMinutes: 60,
        reason: '',
        enabled: true,
        drain: false,
      }}
      onClose={() => onOpenChange(false)}
    />
  ),
});
