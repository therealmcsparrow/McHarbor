// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { FolderAccessDialog } from './FolderAccessDialog';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const saved = vi.fn();

function serve(grants: unknown[]) {
  server.use(
    http.get('*/api/secrets/folders/grants', () => HttpResponse.json({ success: true, data: grants })),
    http.get('*/api/roles', () =>
      HttpResponse.json({ success: true, data: [{ id: 'r-ops', name: 'Ops', permissions: [], isSystem: false }] }),
    ),
    http.get('*/api/users', () => HttpResponse.json({ success: true, data: { items: [], total: 0 } })),
    http.put('*/api/secrets/folders/grants', async ({ request }) => {
      const body = (await request.json()) as { grants: unknown[] };
      saved(body);
      return HttpResponse.json({ success: true, data: body.grants });
    }),
  );
}

describe('FolderAccessDialog', () => {
  beforeEach(() => {
    saved.mockReset();
    grantPermissions(['secrets.view', 'secrets.manage_global']);
  });

  it('says a folder without grants inherits, and a grant only narrows', async () => {
    serve([]);
    renderWithProviders(<FolderAccessDialog open path="team" onOpenChange={vi.fn()} />);
    expect(await screen.findByText(/inherits its parent's access/)).toBeInTheDocument();
  });

  it('saves the ticked actions per principal as flat grants', async () => {
    serve([{ principalType: 'role', principalId: 'r-ops', action: 'view', principalName: 'Ops' }]);
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    renderWithProviders(<FolderAccessDialog open path="team" onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    await user.click(await within(dialog).findByRole('checkbox', { name: 'Reveal for Ops' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save access' }));
    await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
    expect(saved).toHaveBeenCalledWith({
      path: 'team',
      grants: [
        { principalType: 'role', principalId: 'r-ops', action: 'view' },
        { principalType: 'role', principalId: 'r-ops', action: 'reveal' },
      ],
    });
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it('keeps save disabled, naming secrets.manage_global, without it', async () => {
    grantPermissions(['secrets.view', 'secrets.manage']);
    serve([]);
    renderWithProviders(<FolderAccessDialog open path="team" onOpenChange={vi.fn()} />);
    const save = within(await screen.findByRole('dialog')).getByRole('button', { name: 'Save access' });
    expect(save).toBeDisabled();
    await userEvent.setup().hover(save.parentElement ?? save);
    expect((await screen.findAllByText(/secrets\.manage_global/)).length).toBeGreaterThan(0);
    expect(saved).not.toHaveBeenCalled();
  });
});
