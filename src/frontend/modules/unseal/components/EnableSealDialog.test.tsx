// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { EnableSealDialog } from './EnableSealDialog';
import { ShowOnceDialog } from '@resources/components/ShowOnceDialog';

const PASSPHRASE = 'correct horse battery staple';

describe('EnableSealDialog', () => {
  const calls = vi.fn();

  beforeEach(() => {
    calls.mockReset();
    grantPermissions(['seal.manage']);
    server.use(
      http.post('*/api/seal/enable', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({
          success: true,
          data: { recoveryKey: 'MHR1-AAAA', keyMaterialConfigured: false, keyFileRemoved: true, rotationStarted: true },
        });
      }),
    );
  });

  async function fillPassphrase(user: ReturnType<typeof userEvent.setup>, first: string, second: string) {
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('New passphrase'), first);
    await user.type(within(dialog).getByLabelText('Repeat the new passphrase'), second);
    return within(dialog).getByRole('button', { name: 'Turn on the seal' });
  }

  it('keeps confirm disabled for a short or mismatched passphrase', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EnableSealDialog open onOpenChange={vi.fn()} />);
    expect(await fillPassphrase(user, 'too short', 'too short')).toBeDisabled();
    expect(calls).not.toHaveBeenCalled();
  });

  it('sends the passphrase once and hands the recovery key to the caller', async () => {
    const onSuccess = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<EnableSealDialog open onOpenChange={vi.fn()} onSuccess={onSuccess} />);
    await user.click(await fillPassphrase(user, PASSPHRASE, PASSPHRASE));
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ passphrase: PASSPHRASE });
    expect(onSuccess).toHaveBeenCalledWith(expect.objectContaining({ recoveryKey: 'MHR1-AAAA' }));
  });

  it('needs the typed SKIP word to turn on the seal without a recovery key', async () => {
    const user = userEvent.setup();
    renderWithProviders(<EnableSealDialog open onOpenChange={vi.fn()} />);
    const confirm = await fillPassphrase(user, PASSPHRASE, PASSPHRASE);
    await user.click(screen.getByLabelText('Do not make a recovery key'));
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText('Type SKIP to confirm'), 'SKIP');
    await user.click(confirm);
    await waitFor(() =>
      expect(calls).toHaveBeenCalledWith({ passphrase: PASSPHRASE, skipRecoveryKey: true, confirm: 'SKIP' }),
    );
  });

  it('renders confirm disabled, naming seal.manage, when the permission is missing', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    renderWithProviders(<EnableSealDialog open onOpenChange={vi.fn()} />);
    const confirm = await fillPassphrase(user, PASSPHRASE, PASSPHRASE);
    expect(confirm).toBeDisabled();
    await user.hover(confirm.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the seal.manage permission')).not.toHaveLength(0);
    expect(calls).not.toHaveBeenCalled();
  });
});

describe('ShowOnceDialog', () => {
  it('cannot be finished or closed until the operator ticks that the key is stored', async () => {
    const onDone = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <ShowOnceDialog secret="MHR1-SECRET" title="Your recovery key" description="Keep it" onDone={onDone} />,
    );
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('MHR1-SECRET')).toBeInTheDocument();
    const done = within(dialog).getByRole('button', { name: 'Done' });
    expect(done).toBeDisabled();
    await user.keyboard('{Escape}');
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    await user.click(within(dialog).getByLabelText('I have stored this somewhere safe'));
    await user.click(done);
    expect(onDone).toHaveBeenCalledTimes(1);
  });
});
