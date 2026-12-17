// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PolicySafetyDialog } from './PolicySafetyDialog';
import { CreateUpdatePolicyForm } from './CreateUpdatePolicyForm';
import type { UpdatePolicy } from '../hooks/useUpdates';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';

const policy: UpdatePolicy = {
  id: 'p1',
  name: 'nightly',
  containerMatch: '*',
  imageMatch: '*',
  schedule: '0 3 * * *',
  strategy: 'latest',
  autoRestart: true,
  enabled: true,
  lastRunAt: '',
  lastRunStatus: '',
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
  minImageAgeHours: 0,
  scanGate: 'off',
  rollbackOnUnhealthy: true,
  healthTimeoutSeconds: 120,
  settleSeconds: 30,
};

function renderDialog(onSave = vi.fn(() => Promise.resolve())) {
  renderWithProviders(
    <PolicySafetyDialog policy={policy} open onOpenChange={() => undefined} saving={false} onSave={onSave} />,
  );
  return onSave;
}

describe('PolicySafetyDialog rollback settings', () => {
  beforeEach(() => grantPermissions(['updates.view', 'updates.manage']));

  it('shows the stored rollback settings, translated', async () => {
    renderDialog();
    const toggle = await screen.findByRole('switch', { name: 'Roll back if the new container is unhealthy' });
    expect(toggle).toBeChecked();
    expect(screen.getByLabelText('Health wait (seconds)')).toHaveValue(120);
    expect(screen.getByLabelText('Settle time (seconds)')).toHaveValue(30);
  });

  it('saves the toggle and both waits with the other gates', async () => {
    const user = userEvent.setup();
    const onSave = renderDialog();
    const timeout = await screen.findByLabelText('Health wait (seconds)');
    await user.clear(timeout);
    await user.type(timeout, '300');
    const settle = screen.getByLabelText('Settle time (seconds)');
    await user.clear(settle);
    await user.type(settle, '45');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
    expect(onSave).toHaveBeenCalledWith({
      minImageAgeHours: 0,
      scanGate: 'off',
      rollbackOnUnhealthy: true,
      healthTimeoutSeconds: 300,
      settleSeconds: 45,
    });
  });

  it('turns rollback off and locks the waits it no longer uses', async () => {
    const user = userEvent.setup();
    const onSave = renderDialog();
    await user.click(await screen.findByRole('switch', { name: 'Roll back if the new container is unhealthy' }));
    expect(screen.getByLabelText('Health wait (seconds)')).toBeDisabled();
    expect(screen.getByLabelText('Settle time (seconds)')).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ rollbackOnUnhealthy: false }));
  });

  it('starts a new policy with rollback on at 120 and 30 seconds', async () => {
    const user = userEvent.setup();
    const onCreate = vi.fn(() => Promise.resolve());
    renderWithProviders(<CreateUpdatePolicyForm creating={false} onCreate={onCreate} onCancel={() => undefined} />);
    expect(await screen.findByRole('switch', { name: 'Roll back if the new container is unhealthy' })).toBeChecked();
    await user.type(screen.getByPlaceholderText('Nightly updates'), 'nightly');
    await user.click(screen.getByRole('button', { name: 'Create' }));
    await waitFor(() => expect(onCreate).toHaveBeenCalledTimes(1));
    expect(onCreate).toHaveBeenCalledWith(
      expect.objectContaining({ rollbackOnUnhealthy: true, healthTimeoutSeconds: 120, settleSeconds: 30 }),
    );
  });
});
