// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { VolumeFilesPanel } from './VolumeFilesPanel';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const listing = (path: string) => ({
  path,
  truncated: path === '',
  runningContainers: ['postgres'],
  entries:
    path === ''
      ? [
          { name: 'conf', type: 'dir', size: 0, mode: '0755', modTime: '2026-12-01T10:00:00Z' },
          { name: 'app.yml', type: 'file', size: 12, mode: '0644', modTime: '2026-12-01T10:00:00Z' },
          { name: 'big.bin', type: 'file', size: 5 << 20, mode: '0644', modTime: '2026-12-01T10:00:00Z' },
          {
            name: 'escape',
            type: 'symlink',
            size: 0,
            mode: '0777',
            modTime: '2026-12-01T10:00:00Z',
            linkTarget: '/etc',
          },
        ]
      : [{ name: 'inner.txt', type: 'file', size: 3, mode: '0600', modTime: '2026-12-01T10:00:00Z' }],
});

describe('VolumeFilesPanel', () => {
  const asked = vi.fn();

  beforeEach(() => {
    asked.mockReset();
    server.use(
      http.get('*/api/volumes/pgdata/files', ({ request }) => {
        const path = new URL(request.url).searchParams.get('path') ?? '';
        asked(path);
        return HttpResponse.json({ success: true, data: listing(path) });
      }),
    );
  });

  it('lists a folder, opens a subfolder and warns about running containers', async () => {
    grantPermissions(['volumes.browse', 'volumes.write']);
    const user = userEvent.setup();
    renderWithProviders(<VolumeFilesPanel volumeName="pgdata" />);
    expect(await screen.findByText('app.yml')).toBeInTheDocument();
    expect(screen.getByText('/etc')).toBeInTheDocument();
    expect(screen.getAllByText(/Running containers use this volume: postgres/).length).toBeGreaterThan(0);
    expect(screen.getByText(/Only the first 4 entries/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'conf' }));
    expect(await screen.findByText('inner.txt')).toBeInTheDocument();
    expect(asked).toHaveBeenLastCalledWith('conf');
  });

  it('renders every write control disabled, naming volumes.write, for a browse-only user', async () => {
    grantPermissions(['volumes.browse']);
    const user = userEvent.setup();
    renderWithProviders(<VolumeFilesPanel volumeName="pgdata" />);
    const row = (await screen.findByText('app.yml')).closest('tr') as HTMLElement;
    for (const name of ['Edit', 'Rename', 'Delete']) {
      expect(within(row).getByRole('button', { name })).toBeDisabled();
    }
    expect(within(row).getByRole('button', { name: 'Download' })).toBeEnabled();
    const upload = screen.getByRole('button', { name: 'Upload' });
    expect(upload).toBeDisabled();
    await user.hover(upload.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the volumes.write permission')).not.toHaveLength(0);
  });

  it('opens the delete confirmation instead of deleting, and only edits small regular files', async () => {
    grantPermissions(['volumes.browse', 'volumes.write']);
    const deletes = vi.fn();
    server.use(
      http.delete('*/api/volumes/pgdata/files', () => {
        deletes();
        return HttpResponse.json({ success: true });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<VolumeFilesPanel volumeName="pgdata" />);
    const row = (await screen.findByText('app.yml')).closest('tr') as HTMLElement;
    const big = screen.getByText('big.bin').closest('tr') as HTMLElement;
    expect(within(big).getByRole('button', { name: 'Edit' })).toBeDisabled();
    expect(within(row).getByRole('button', { name: 'Edit' })).toBeEnabled();
    const link = screen.getByText('escape').closest('tr') as HTMLElement;
    expect(within(link).getByRole('button', { name: 'Download' })).toBeDisabled();
    await user.click(within(row).getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/app\.yml is deleted from the volume/)).toBeInTheDocument();
    expect(within(dialog).getByText(/Running containers use this volume: postgres/)).toBeInTheDocument();
    expect(deletes).not.toHaveBeenCalled();
  });

  it('puts a refused download behind the row error icon with the server message', async () => {
    grantPermissions(['volumes.browse']);
    server.use(
      http.get('*/api/volumes/pgdata/files/download', () =>
        HttpResponse.json(
          { success: false, error: 'The file or folder is larger than 512 MiB', code: 'err.volume.file_too_large' },
          { status: 413 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<VolumeFilesPanel volumeName="pgdata" />);
    const row = (await screen.findByText('app.yml')).closest('tr') as HTMLElement;
    await user.click(within(row).getByRole('button', { name: 'Download' }));
    await user.click(await within(row).findByRole('button', { name: 'View the error' }));
    expect(await screen.findByText(/larger than 512 MiB/)).toBeInTheDocument();
  });

  it('asks for nothing without volumes.browse', async () => {
    grantPermissions(['volumes.view']);
    renderWithProviders(<VolumeFilesPanel volumeName="pgdata" />);
    expect(await screen.findByText('Requires the volumes.browse permission')).toBeInTheDocument();
    await waitFor(() => expect(asked).not.toHaveBeenCalled());
  });
});
