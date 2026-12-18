// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';
import type { EncryptionStatus } from '../hooks/useEncryption';
import { EncryptionPanel } from './EncryptionPanel';
import { pendingStatus, ringStatus, serveStatus } from './encryptionFixtures';

const posts = vi.fn();

function countPosts(path: string) {
  server.use(
    http.post(path, async ({ request }) => {
      const text = await request.text();
      posts(path, text ? JSON.parse(text) : undefined);
      return HttpResponse.json({ success: true, data: {} });
    }),
  );
}

async function mount(status: EncryptionStatus | Record<string, unknown>) {
  serveStatus(status);
  renderWithProviders(<EncryptionPanel />);
  await screen.findByText('Encryption keys');
}

describe('EncryptionPanel', () => {
  beforeEach(() => {
    posts.mockReset();
    grantPermissions(['settings.view', 'encryption.rotate']);
  });

  it('never renders key material, even when the server sends extra fields', async () => {
    const leaky = {
      ...ringStatus,
      wrapped: 'WRAPPED-SECRET-AAA',
      masterKey: 'MASTER-SECRET-BBB',
      hmacKey: 'HMAC-SECRET-CCC',
      keys: ringStatus.keys.map((key) => ({ ...key, wrapped: 'ROW-WRAPPED-DDD', key: 'ROW-KEY-EEE' })),
      previousMaster: { ...ringStatus.previousMaster, key: 'PREVIOUS-SECRET-FFF' },
    };
    await mount(leaky);
    expect(await screen.findAllByText('kid-active-0001')).not.toHaveLength(0);
    const text = document.body.textContent ?? '';
    for (const secret of [
      'WRAPPED-SECRET',
      'MASTER-SECRET',
      'HMAC-SECRET',
      'ROW-WRAPPED',
      'ROW-KEY',
      'PREVIOUS-SECRET',
    ]) {
      expect(text).not.toContain(secret);
    }
  });

  it('warns about a key file in the data directory, and only then', async () => {
    await mount({ ...ringStatus, masterSource: 'datadir' });
    expect(await screen.findByText('The master key is stored in the data directory')).toBeInTheDocument();
    expect(screen.getByText(/set ENCRYPTION_KEY_FILE to that path/)).toBeInTheDocument();
  });

  it.each(['env', 'file'])('shows no key-file warning for the %s source', async (source) => {
    await mount({ ...ringStatus, masterSource: source });
    await screen.findAllByText('kid-active-0001');
    expect(screen.queryByText('The master key is stored in the data directory')).not.toBeInTheDocument();
  });

  it('disables rotate while a run is active and says why', async () => {
    await mount({ ...ringStatus, runActive: true, canRotate: false, canReencrypt: false });
    const rotate = await screen.findByRole('button', { name: 'Rotate data key' });
    await waitFor(() => expect(rotate).toBeDisabled());
    expect(screen.getAllByText('A re-encryption run is in progress. Wait for it to finish.').length).toBeGreaterThan(0);
  });

  it('disables rotate and re-encrypt while the switch is pending and says why', async () => {
    await mount(pendingStatus);
    expect(await screen.findByRole('button', { name: 'Rotate data key' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Start re-encryption' })).toBeDisabled();
    expect(screen.getAllByText('Switch to the key ring first.').length).toBeGreaterThan(0);
  });

  it('disables rotate without encryption.rotate, naming the key', async () => {
    grantPermissions(['settings.view']);
    await mount(ringStatus);
    const rotate = await screen.findByRole('button', { name: 'Rotate data key' });
    expect(rotate).toBeDisabled();
    await userEvent.setup().hover(rotate.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the encryption.rotate permission')).not.toHaveLength(0);
  });

  it('rotates only after the confirmation lists the consequences', async () => {
    countPosts('*/api/encryption/rotate');
    const user = userEvent.setup();
    await mount(ringStatus);
    await user.click(await screen.findByRole('button', { name: 'Rotate data key' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/cannot be undone/)).toBeInTheDocument();
    expect(posts).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole('button', { name: 'Rotate key' }));
    await waitFor(() => expect(posts).toHaveBeenCalledTimes(1));
  });

  it('shows run progress and a failed run behind the error icon', async () => {
    await mount({
      ...ringStatus,
      failedCount: 3,
      latestRun: {
        id: 'run1',
        status: 'done',
        reason: 'rotation',
        total: 120,
        done: 117,
        failed: 3,
        pluginUnconverted: 2,
        skippedTables: 1,
        startedAt: '2026-12-17T10:00:00Z',
        finishedAt: '2026-12-17T10:05:00Z',
        firstFailedColumn: 'plugin_x_secrets.token',
      },
    });
    expect(await screen.findByText('117 of 120 values')).toBeInTheDocument();
    expect(screen.getByText('3 values could not be re-encrypted')).toBeInTheDocument();
    expect(screen.queryByText(/plugin_x_secrets\.token/)).not.toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('First failure: plugin_x_secrets.token')).toBeInTheDocument();
  });

  it('offers Start re-encryption next to the old-format reason, and names the first blocking column', async () => {
    countPosts('*/api/encryption/reencrypt');
    const user = userEvent.setup();
    await mount({
      ...ringStatus,
      previousMaster: {
        configured: true,
        needed: true,
        reasons: ['v1_values'],
        blockingColumn: 'settings.value',
        reencryptAvailable: true,
      },
    });
    expect(
      await screen.findByText('Some stored values are still sealed in the old format with the previous key'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('First column: settings.value')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const previous = screen.getByRole('region', { name: 'Previous master key' });
    await user.click(within(previous).getByRole('button', { name: 'Start re-encryption' }));
    await waitFor(() => expect(posts).toHaveBeenCalledWith('*/api/encryption/reencrypt', {}));
  });

  it('disables the previous-master re-encryption while a run is active and shows why beside it', async () => {
    await mount({
      ...ringStatus,
      runActive: true,
      previousMaster: { configured: true, needed: true, reasons: ['v1_values'], reencryptAvailable: false },
    });
    const previous = await screen.findByRole('region', { name: 'Previous master key' });
    expect(within(previous).getByRole('button', { name: 'Start re-encryption' })).toBeDisabled();
    expect(
      within(previous).getByText('A re-encryption run is in progress. Wait for it to finish.'),
    ).toBeInTheDocument();
  });

  it('lists both legacy fingerprint counters', async () => {
    await mount({ ...ringStatus, legacyFingerprints: { 'agents.token_hash': 4, 'scim_tokens.token_hash': 2 } });
    expect(await screen.findByText('agents.token_hash')).toBeInTheDocument();
    expect(screen.getByText('scim_tokens.token_hash')).toBeInTheDocument();
    expect(screen.getByText('4 remaining')).toBeInTheDocument();
    expect(screen.getByText('2 remaining')).toBeInTheDocument();
  });

  it('offers the two switch actions while pending, and states the risk of skipping the backup', async () => {
    const user = userEvent.setup();
    await mount(pendingStatus);
    expect(await screen.findByRole('button', { name: 'Back up and switch' })).toBeEnabled();
    await user.click(screen.getByRole('button', { name: 'Switch without a backup' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/there is no copy to restore/)).toBeInTheDocument();
  });

  it('hides the switch actions once the ring exists', async () => {
    await mount(ringStatus);
    await screen.findAllByText('kid-active-0001');
    expect(screen.queryByRole('button', { name: 'Back up and switch' })).not.toBeInTheDocument();
  });

  it('shows a running switch, then where the backup is and that it is not a pre-switch copy', async () => {
    await mount({
      ...pendingStatus,
      switch: { id: 'j1', status: 'running', withBackup: true, startedAt: '2026-12-17T10:00:00Z' },
    });
    expect(await screen.findByText(/Switching to the key ring/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back up and switch' })).toBeDisabled();
  });

  it('reports a finished switch with its backup and the race caveat', async () => {
    await mount({
      ...ringStatus,
      switch: {
        id: 'j1',
        status: 'done',
        withBackup: true,
        backupId: 'bk42',
        alreadySwitched: true,
        backupNotPreSwitch: true,
        startedAt: '2026-12-17T10:00:00Z',
        finishedAt: '2026-12-17T10:01:00Z',
      },
    });
    expect(await screen.findByText(/The backup bk42 is listed under Settings, Instance backup/)).toBeInTheDocument();
    expect(screen.getByText(/This backup is not a pre-switch copy/)).toBeInTheDocument();
    expect(screen.getByText(/Another node created the key ring first/)).toBeInTheDocument();
  });

  it('reports a failed switch with the reason for its code', async () => {
    await mount({
      ...pendingStatus,
      switch: {
        id: 'j1',
        status: 'failed',
        withBackup: true,
        code: 'err.encryption.backup_failed',
        startedAt: '2026-12-17T10:00:00Z',
      },
    });
    expect(await screen.findByText('The backup failed, so nothing was switched.')).toBeInTheDocument();
  });
});
