// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SecretFolder } from '@core/types/secrets';
import { SecretFolderTree } from './SecretFolderTree';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const folder = (path: string, over: Partial<SecretFolder> = {}): SecretFolder => ({
  path,
  explicit: true,
  hasGrants: false,
  restricted: false,
  secretCount: 1,
  canManage: true,
  ...over,
});

const renamed = vi.fn();

describe('SecretFolderTree', () => {
  beforeEach(() => {
    renamed.mockReset();
    grantPermissions(['secrets.view', 'secrets.manage']);
    server.use(
      http.post('*/api/secrets/folders/rename', async ({ request }) => {
        renamed(await request.json());
        return HttpResponse.json({ success: true, data: { secrets: 1, folders: 1 } });
      }),
    );
  });

  it('renames a folder through the dialog, moving it and what is below it', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <SecretFolderTree
        folders={[folder('team'), folder('team/db')]}
        selected=""
        onSelect={vi.fn()}
        total={2}
        ungrouped={0}
      />,
    );
    const [renameTeam] = screen.getAllByRole('button', { name: 'Rename or move folder' });
    if (!renameTeam) throw new Error('no rename button');
    await user.click(renameTeam);
    const dialog = await screen.findByRole('dialog');
    const input = within(dialog).getByRole('textbox', { name: 'Folder path' });
    await user.clear(input);
    await user.type(input, 'platform');
    await user.click(within(dialog).getByRole('button', { name: 'Move folder' }));
    await waitFor(() => expect(renamed).toHaveBeenCalledWith({ from: 'team', to: 'platform' }));
  });

  it('disables the folder actions the folder does not grant, and counts the subtree', async () => {
    renderWithProviders(
      <SecretFolderTree
        folders={[
          folder('locked', { canManage: false, hasGrants: true, restricted: true, secretCount: 2 }),
          folder('locked/x', { canManage: false }),
        ]}
        selected=""
        onSelect={vi.fn()}
        total={3}
        ungrouped={0}
      />,
    );
    for (const button of screen.getAllByRole('button', { name: 'Rename or move folder' }))
      expect(button).toBeDisabled();
    for (const button of screen.getAllByRole('button', { name: 'Delete folder' })) expect(button).toBeDisabled();
    expect(screen.getByRole('button', { name: /^locked.*3$/ })).toBeInTheDocument();
    expect(renamed).not.toHaveBeenCalled();
  });

  it('hides nothing but disables access editing without secrets.manage_global', async () => {
    renderWithProviders(
      <SecretFolderTree folders={[folder('team')]} selected="" onSelect={vi.fn()} total={1} ungrouped={0} />,
    );
    expect(screen.getByRole('button', { name: 'Access to team' })).toBeDisabled();
  });
});
