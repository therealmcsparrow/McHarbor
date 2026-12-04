// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { EditEnvironmentDialog } from './EditEnvironmentDialog';
import type { EnvironmentInfo } from '../hooks/useEnvironments';
import { grantPermissions } from '../../../test/permissions';

const hookMocks = vi.hoisted(() => ({ updateMutate: vi.fn(), locationMutate: vi.fn() }));

vi.mock('../hooks/useEnvironmentActions', () => ({
  useUpdateEnvironment: () => ({ mutate: hookMocks.updateMutate, isPending: false }),
}));

vi.mock('../hooks/useEnvironmentLocation', () => ({
  useSetEnvironmentLocation: () => ({ mutate: hookMocks.locationMutate, isPending: false }),
  parseCoordinate: (value: string) => (value.trim() === '' ? null : Number(value)),
}));

vi.mock('@resources/components/ui/Select', () => ({
  Select: ({
    value,
    onChange,
    options,
  }: {
    value: string;
    onChange: (value: string) => void;
    options: { value: string; label: string }[];
  }) => (
    <select value={value} onChange={(event) => onChange(event.target.value)}>
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  ),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => {
      const translations: Record<string, string> = {
        'connectionTypes.socket': 'Unix Socket',
        'connectionTypes.agent': 'Remote Agent',
        'create.runtimeAuto': 'Auto-detect',
        'runtime.docker': 'Docker',
        'runtime.podman': 'Podman',
        'create.runtime': 'Container runtime',
        'actions.save': 'Save',
      };
      return translations[key] ?? key;
    },
  }),
}));

const env: EnvironmentInfo = {
  id: 'e1',
  name: 'Pod host',
  connectionType: 'socket',
  socketPath: '/run/podman/podman.sock',
  dockerVersion: null,
  isDefault: false,
  isActive: true,
  lastConnected: null,
  runtime: 'podman',
  location: null,
  scheduledUpdateCheckEnabled: false,
  automaticImagePruningEnabled: false,
  trackContainerEventsEnabled: false,
  collectContainerMetricsEnabled: false,
  highlightContainerChangesEnabled: false,
  dockerDiskUsageNotificationsEnabled: false,
  dockerDiskUsageThresholdPercent: 80,
  dockerDiskUsageUseGlobalDefault: true,
  timezone: 'UTC',
  logRetentionDays: 30,
  containerPruneEnabled: false,
  containerPruneStoppedDays: 7,
  imagePruneDanglingOnly: true,
  autoUpdateEnabled: false,
  autoUpdateWindowStart: '02:00',
  autoUpdateWindowEnd: '04:00',
  autoUpdateDays: '',
  metricRetentionHours: 24,
};

describe('EditEnvironmentDialog runtime selector', () => {
  beforeEach(() => {
    grantPermissions('*');
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it('shows the stored runtime and leaves it out of the request when it was not changed', () => {
    render(<EditEnvironmentDialog open onOpenChange={vi.fn()} env={env} />);
    expect(screen.getByDisplayValue('Podman')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(hookMocks.updateMutate.mock.calls[0]?.[0].data).not.toHaveProperty('runtime');
  });

  it('sends the runtime the operator picked, including auto to hand it back to detection', () => {
    render(<EditEnvironmentDialog open onOpenChange={vi.fn()} env={env} />);
    fireEvent.change(screen.getByDisplayValue('Podman'), { target: { value: 'auto' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(hookMocks.updateMutate.mock.calls[0]?.[0].data).toMatchObject({ runtime: 'auto' });
  });
});
