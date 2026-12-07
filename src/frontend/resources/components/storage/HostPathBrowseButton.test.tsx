// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { HostPathBrowseButton } from './HostPathBrowseButton';

type Folder = { path: string; parent: string; entries: { name: string; link?: boolean }[] };

const FOLDERS: Record<string, Folder> = {
  '/': { path: '/', parent: '', entries: [{ name: 'srv' }] },
  '/srv': { path: '/srv', parent: '/', entries: [{ name: 'data' }, { name: 'media', link: true }] },
  '/srv/data': { path: '/srv/data', parent: '/srv', entries: [] },
};

/** Serves the browse route from FOLDERS and records every requested ?path= ('' when absent). */
function serveFolders() {
  const asked: string[] = [];
  server.use(
    http.get('*/api/data-root/env-1/browse', ({ request }) => {
      const path = new URL(request.url).searchParams.get('path') ?? '';
      asked.push(path);
      const folder = FOLDERS[path === '' ? '/' : path];
      if (!folder) {
        return HttpResponse.json(
          { success: false, error: 'That folder does not exist on the host', code: 'err.data_root.browse_missing' },
          { status: 409 },
        );
      }
      return HttpResponse.json({ success: true, data: { ...folder, truncated: false, containerView: false } });
    }),
  );
  return asked;
}

function renderButton(props: Partial<Parameters<typeof HostPathBrowseButton>[0]> = {}) {
  const onSelect = vi.fn();
  renderWithProviders(<HostPathBrowseButton envId="env-1" value="/srv" onSelect={onSelect} {...props} />);
  return { onSelect, button: screen.getByRole('button', { name: 'Browse folders' }) };
}

describe('HostPathBrowseButton', () => {
  it('is disabled without data_root.browse and never asks the server', async () => {
    const asked = serveFolders();
    grantPermissions(['environments.view']);
    const { button } = renderButton();
    expect(button).toBeDisabled();
    await userEvent.click(button);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(asked).toEqual([]);
  });

  it('accepts a grant scoped to the environment it browses', () => {
    grantPermissions([], { 'env-1': ['data_root.browse'] });
    expect(renderButton().button).toBeEnabled();
  });

  it('is disabled with no environment selected', () => {
    grantPermissions(['data_root.browse']);
    expect(renderButton({ envId: '' }).button).toBeDisabled();
  });

  it('opens at the field value, walks into a folder and hands back the chosen path', async () => {
    const asked = serveFolders();
    grantPermissions(['data_root.browse']);
    const { onSelect, button } = renderButton();
    await userEvent.click(button);
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(await within(dialog).findByRole('button', { name: 'data' }));
    await waitFor(() => expect(within(dialog).getByRole('textbox', { name: 'Folder path' })).toHaveValue('/srv/data'));
    expect(await within(dialog).findByText('This folder has no sub-folders.')).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Select this folder' }));
    expect(onSelect).toHaveBeenCalledWith('/srv/data');
    expect(asked).toEqual(['/srv', '/srv/data']);
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it('marks a symlinked folder and opens the server default for a value that is not a path', async () => {
    const asked = serveFolders();
    grantPermissions(['data_root.browse']);
    renderButton({ value: 'relative/dir' });
    await userEvent.click(screen.getByRole('button', { name: 'Browse folders' }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByRole('button', { name: 'srv' })).toBeInTheDocument();
    expect(asked).toEqual(['']);
    await userEvent.click(within(dialog).getByRole('button', { name: 'srv' }));
    expect(await within(dialog).findByRole('button', { name: /media/ })).toHaveTextContent('symlink');
  });

  it('shows the server refusal for a missing folder, blocks Select and goes up from the folder asked for', async () => {
    const asked = serveFolders();
    grantPermissions(['data_root.browse']);
    const { onSelect } = renderButton({ value: '/srv/gone' });
    await userEvent.click(screen.getByRole('button', { name: 'Browse folders' }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText(/That folder does not exist on the host/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Select this folder' })).toBeDisabled();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Up one level' }));
    expect(await within(dialog).findByRole('button', { name: 'data' })).toBeInTheDocument();
    expect(asked).toEqual(['/srv/gone', '/srv']);
    expect(onSelect).not.toHaveBeenCalled();
  });

  it('opens a typed path on Enter', async () => {
    const asked = serveFolders();
    grantPermissions(['data_root.browse']);
    renderButton();
    await userEvent.click(screen.getByRole('button', { name: 'Browse folders' }));
    const dialog = await screen.findByRole('dialog');
    const field = within(dialog).getByRole('textbox', { name: 'Folder path' });
    await within(dialog).findByRole('button', { name: 'data' });
    await userEvent.clear(field);
    await userEvent.type(field, '/{Enter}');
    expect(await within(dialog).findByRole('button', { name: 'srv' })).toBeInTheDocument();
    expect(asked).toEqual(['/srv', '/']);
  });
});
