// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { appToast, toastError } from '@resources/utils/toast';
import { grantPermissions } from '../../../../test/permissions';
import { server } from '../../../../test/server';
import { renderWithHostToasts } from './encryptionFixtures';
import { SwitchBackupDialog } from './SwitchBackupDialog';

vi.mock('@resources/utils/toast', () => ({
  appToast: { success: vi.fn(), info: vi.fn(), error: vi.fn(), warning: vi.fn() },
  toastError: vi.fn(),
}));

const calls = vi.fn();

const passphraseRequired = () =>
  HttpResponse.json(
    {
      success: false,
      error: 'A backup passphrase is required',
      code: 'err.encryption.backup_passphrase_required',
    },
    { status: 400 },
  );

function answerWith(first: () => Response) {
  server.use(
    http.post('*/api/encryption/switch', async ({ request }) => {
      const body = (await request.json()) as { withBackup: boolean; passphrase?: string };
      calls(body);
      return body.passphrase === undefined ? first() : HttpResponse.json({ success: true, data: { id: 'job1' } });
    }),
  );
}

function mount() {
  const onOpenChange = vi.fn();
  renderWithHostToasts(<SwitchBackupDialog open onOpenChange={onOpenChange} />);
  return { onOpenChange };
}

async function confirm() {
  const dialog = await screen.findByRole('dialog');
  return within(dialog).getByRole('button', { name: 'Back up and switch' });
}

describe('SwitchBackupDialog', () => {
  beforeEach(() => {
    calls.mockReset();
    vi.mocked(toastError).mockClear();
    vi.mocked(appToast.success).mockClear();
    grantPermissions(['encryption.rotate']);
    answerWith(passphraseRequired);
  });

  it('asks for no passphrase until the server says none is usable', async () => {
    const user = userEvent.setup();
    mount();
    expect(screen.queryByLabelText('Backup passphrase')).not.toBeInTheDocument();
    await user.click(await confirm());
    expect(await screen.findByLabelText('Backup passphrase')).toBeInTheDocument();
    expect(calls).toHaveBeenCalledWith({ withBackup: true });
  });

  it('blocks the submit while the two passphrases differ or are too short', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await confirm());
    await user.type(await screen.findByLabelText('Backup passphrase'), 'correct horse battery');
    await user.type(screen.getByLabelText('Repeat the passphrase'), 'correct horse batterX');
    expect(screen.getByText('The two passphrases do not match.')).toBeInTheDocument();
    expect(await confirm()).toBeDisabled();
    expect(calls).toHaveBeenCalledTimes(1);
  });

  it('sends the passphrase once both entries match, and never shows it back', async () => {
    const user = userEvent.setup();
    const { onOpenChange } = mount();
    await user.click(await confirm());
    await user.type(await screen.findByLabelText('Backup passphrase'), 'correct horse battery');
    await user.type(screen.getByLabelText('Repeat the passphrase'), 'correct horse battery');
    await user.click(await confirm());
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(calls).toHaveBeenLastCalledWith({ withBackup: true, passphrase: 'correct horse battery' });
    expect(document.body.textContent).not.toContain('correct horse battery');
  });

  it('moves to the passphrase step without raising a failure toast', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await confirm());
    await screen.findByLabelText('Backup passphrase');
    expect(toastError).not.toHaveBeenCalled();
    expect(appToast.success).not.toHaveBeenCalled();
  });

  it('shows another refusal once, inline, with no toast', async () => {
    answerWith(() =>
      HttpResponse.json(
        { success: false, error: 'The instance backup is not available', code: 'err.encryption.backup_unavailable' },
        { status: 409 },
      ),
    );
    const user = userEvent.setup();
    mount();
    await user.click(await confirm());
    expect(await screen.findAllByText('The instance backup is not available')).toHaveLength(1);
    expect(toastError).not.toHaveBeenCalled();
  });

  it('keeps the dialog open and shows the server message for any other refusal', async () => {
    answerWith(() =>
      HttpResponse.json(
        { success: false, error: 'The instance backup is not available', code: 'err.encryption.backup_unavailable' },
        { status: 409 },
      ),
    );
    const user = userEvent.setup();
    const { onOpenChange } = mount();
    await user.click(await confirm());
    expect(await screen.findByText('The instance backup is not available')).toBeInTheDocument();
    expect(screen.queryByLabelText('Backup passphrase')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
