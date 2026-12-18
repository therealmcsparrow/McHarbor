// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { appToast, toastError } from '@resources/utils/toast';
import { grantPermissions } from '../../../../test/permissions';
import { server } from '../../../../test/server';
import { EncryptionPanel } from './EncryptionPanel';
import { RotateKeyDialog } from './RotateKeyDialog';
import { SwitchWithoutBackupDialog } from './SwitchWithoutBackupDialog';
import { renderWithHostToasts, ringStatus, serveStatus } from './encryptionFixtures';

vi.mock('@resources/utils/toast', () => ({
  appToast: { success: vi.fn(), info: vi.fn(), error: vi.fn(), warning: vi.fn() },
  toastError: vi.fn(),
}));

const refusal = (route: string, error: string, code: string) =>
  server.use(http.post(route, () => HttpResponse.json({ success: false, error, code }, { status: 409 })));

describe('where an encryption failure is shown', () => {
  beforeEach(() => {
    vi.mocked(toastError).mockClear();
    vi.mocked(appToast.success).mockClear();
    grantPermissions(['settings.view', 'encryption.rotate']);
  });

  it('shows a refused rotation once, inside the dialog, with no toast', async () => {
    refusal('*/api/encryption/rotate', 'A re-encryption run is still in progress', 'err.encryption.run_active');
    const user = userEvent.setup();
    renderWithHostToasts(<RotateKeyDialog open onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Rotate key' }));
    expect(await screen.findAllByText('A re-encryption run is still in progress')).toHaveLength(1);
    expect(toastError).not.toHaveBeenCalled();
  });

  it('shows a refused switch without a backup once, inside the dialog, with no toast', async () => {
    refusal(
      '*/api/encryption/switch',
      'This install is not waiting for the switch',
      'err.encryption.not_pending_switch',
    );
    const user = userEvent.setup();
    renderWithHostToasts(<SwitchWithoutBackupDialog open onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Switch without a backup' }));
    expect(await screen.findAllByText('This install is not waiting for the switch')).toHaveLength(1);
    expect(toastError).not.toHaveBeenCalled();
  });

  it('toasts a refused re-encryption once, because the button has no inline surface', async () => {
    serveStatus(ringStatus);
    refusal('*/api/encryption/reencrypt', 'A re-encryption run is still in progress', 'err.encryption.run_active');
    const user = userEvent.setup();
    renderWithHostToasts(<EncryptionPanel />);
    await user.click(await screen.findByRole('button', { name: 'Start re-encryption' }));
    await vi.waitFor(() => expect(toastError).toHaveBeenCalledTimes(1));
    expect(screen.queryByText('A re-encryption run is still in progress')).not.toBeInTheDocument();
  });
});
