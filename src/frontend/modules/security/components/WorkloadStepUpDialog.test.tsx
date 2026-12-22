// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { WorkloadStepUpDialog } from './WorkloadStepUpDialog';

describe('WorkloadStepUpDialog', () => {
  const bodies = vi.fn();

  beforeEach(() => {
    bodies.mockReset();
    grantPermissions(['api_keys.workload.manage']);
  });

  it('opens the workload policy step-up window and only then continues', async () => {
    server.use(
      http.post('*/api/auth/sudo', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-22T00:05:00Z' } });
      }),
    );
    const onConfirmed = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<WorkloadStepUpDialog open onOpenChange={() => undefined} onConfirmed={onConfirmed} />);
    const confirm = screen.getByRole('button', { name: 'Confirm' });
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText('Password'), 'hunter2hunter2');
    await user.click(confirm);
    await waitFor(() => expect(onConfirmed).toHaveBeenCalledTimes(1));
    expect(bodies).toHaveBeenCalledWith({ scope: 'api_keys.workload_policy', password: 'hunter2hunter2' });
  });

  it('keeps the dialog open with the server message when the password is wrong', async () => {
    const message = 'The password or code is not correct';
    server.use(
      http.post('*/api/auth/sudo', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.auth.sudo_failed' }, { status: 401 }),
      ),
    );
    const onConfirmed = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<WorkloadStepUpDialog open onOpenChange={() => undefined} onConfirmed={onConfirmed} />);
    await user.type(screen.getByLabelText('Password'), 'wrong');
    await user.click(screen.getByRole('button', { name: 'Confirm' }));
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(onConfirmed).not.toHaveBeenCalled();
  });
});
