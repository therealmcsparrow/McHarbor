// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { ViewSealedFilesDialog } from './ViewSealedFilesDialog';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const SUDO_REQUIRED = {
  success: false,
  error: 'Confirm your password or authentication code to continue',
  code: 'err.auth.sudo_required',
};

function serve({ windowOpen }: { windowOpen: boolean }) {
  let open = windowOpen;
  const sudo = vi.fn();
  const content = vi.fn();
  server.use(
    http.get('*/api/secrets/sealed/own1/files', () =>
      open
        ? HttpResponse.json({ success: true, data: [{ name: 'db_password', size: 12 }] })
        : HttpResponse.json(SUDO_REQUIRED, { status: 403 }),
    ),
    http.get('*/api/secrets/sealed/own1/content', ({ request }) => {
      content(new URL(request.url).searchParams.get('path'));
      return open
        ? HttpResponse.json({ success: true, data: { path: 'db_password', content: 'hunter2' } })
        : HttpResponse.json(SUDO_REQUIRED, { status: 403 });
    }),
    http.post('*/api/auth/sudo', async ({ request }) => {
      sudo(await request.json());
      open = true;
      return HttpResponse.json({ success: true, data: { expiresAt: '2026-12-21T00:00:00Z', expiresIn: 300 } });
    }),
  );
  return { sudo, content };
}

function renderDialog() {
  return renderWithProviders(<ViewSealedFilesDialog open onOpenChange={() => {}} owner="own1" environmentId="env1" />);
}

describe('ViewSealedFilesDialog', () => {
  it('asks for a step-up when the server answers sudo-required, then lists the files', async () => {
    grantPermissions(['secrets.mount.view']);
    const { sudo } = serve({ windowOpen: false });
    const user = userEvent.setup();
    renderDialog();

    expect(await screen.findByText('Confirm your identity to view the sealed files.')).toBeInTheDocument();
    expect(screen.queryByText('db_password')).not.toBeInTheDocument();

    await user.type(screen.getByLabelText('Password'), 'hunter2');
    await user.click(screen.getByRole('button', { name: 'Confirm' }));

    expect(await screen.findByText('db_password')).toBeInTheDocument();
    expect(sudo).toHaveBeenCalledWith(expect.objectContaining({ scope: 'secrets.reveal', password: 'hunter2' }));
  });

  it('shows a file only when asked, and never lists content up front', async () => {
    grantPermissions(['secrets.mount.view']);
    const { content } = serve({ windowOpen: true });
    const user = userEvent.setup();
    renderDialog();

    await screen.findByText('db_password');
    expect(content).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: 'Show' }));

    expect(await screen.findByText('hunter2')).toBeInTheDocument();
    await waitFor(() => expect(content).toHaveBeenCalledWith('db_password'));
  });

  it('disables Show without secrets.mount.view and names the key', async () => {
    grantPermissions(['secrets.view']);
    serve({ windowOpen: true });
    renderDialog();

    await screen.findByText('db_password');
    expect(screen.getByRole('button', { name: 'Show' })).toBeDisabled();
  });
});
